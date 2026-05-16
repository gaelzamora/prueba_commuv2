package controllers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/lib/pq"
	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

type LocationUpdate struct {
	VendorID string  `json:"vendor_id"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
}

type VendorProfile struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Rating      float64 `json:"rating"`
	DistanceStr string  `json:"distance,omitempty"` // Lo usaremos luego
}

type Handler struct {
	RDB *redis.Client
	DB *sql.DB
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}


func (h *Handler) UpdateLocation(w http.ResponseWriter, r *http.Request) {
	var data LocationUpdate
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		http.Error(w, "JSON invalido", http.StatusBadRequest)
		return
	}

	h.RDB.GeoAdd(ctx, "vendedores_activos", &redis.GeoLocation{
		Name:      data.VendorID,
		Longitude: data.Lng,
		Latitude:  data.Lat,
	})

	payload, _ := json.Marshal(data)
	h.RDB.Publish(ctx, "vendedores:actualizaciones", payload)

	fmt.Printf("Movimiento publicado para: %s\n", data.VendorID)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) Nearby(w http.ResponseWriter, r *http.Request) {
		latStr := r.URL.Query().Get("lat")
		lngStr := r.URL.Query().Get("lng")

		var lat, lng float64
		fmt.Sscanf(latStr, "%f", &lat)
		fmt.Sscanf(lngStr, "%f", &lng)

		// 1. Preguntar a Redis qué IDs están a 15km
		vendedoresCercanos, err := h.RDB.GeoSearch(ctx, "vendedores_activos", &redis.GeoSearchQuery{
			Longitude:  lng,
			Latitude:   lat,
			Radius:     15,
			RadiusUnit: "km",
			Sort:       "ASC",
			Count:      50,
		}).Result()

		if err != nil {
			http.Error(w, "Error al buscar en el radar", http.StatusInternalServerError)
			return
		}

		// Si no hay nadie cerca, devolvemos un array vacío de inmediato y ahorramos un viaje a Postgres
		if len(vendedoresCercanos) == 0 {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("[]"))
			return
		}

		// 2. Preguntar a PostgreSQL por los detalles de esos IDs específicos
		// Usamos pq.Array para pasar todos los IDs de golpe en una sola consulta
		query := `SELECT id, name, category, rating FROM vendors WHERE id = ANY($1);`
		rows, err := h.DB.Query(query, pq.Array(vendedoresCercanos))
		if err != nil {
			http.Error(w, "Error al consultar perfiles", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		// Mapear los resultados de la BD a nuestro slice de structs
		var perfiles []VendorProfile
		for rows.Next() {
			var p VendorProfile
			if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Rating); err != nil {
				continue
			}
			perfiles = append(perfiles, p)
		}

		// 3. Responder al cliente con la información completa
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(perfiles)
}

func (h *Handler) WS(w http.ResponseWriter, r *http.Request) {
		// Elevar la conexión HTTP normal a una conexión WebSocket
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("Error al subir a WebSocket: %v", err)
			return
		}
		defer conn.Close()
		fmt.Println("🔌 Cliente conectado por WebSocket")

		// Suscribirse al canal de actualizaciones de Redis
		pubsub := h.RDB.Subscribe(ctx, "vendedores:actualizaciones")
		defer pubsub.Close()

		// Canal de Go que recibe los mensajes de Redis
		ch := pubsub.Channel()

		// Bucle infinito: se queda esperando mensajes de Redis y los manda al cliente
		for msg := range ch {
			// Enviar el mensaje directamente al cliente de React Native a través del "tubo"
			err := conn.WriteMessage(websocket.TextMessage, []byte(msg.Payload))
			if err != nil {
				fmt.Println("❌ Cliente desconectado del WebSocket")
				break // Rompe el ciclo si el cliente cierra la app
			}
		}
}