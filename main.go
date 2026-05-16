package main

import (
	"commu-api/config"
	"commu-api/controllers"
	"database/sql" // Importar la interfaz de BD de Go
	"fmt"
	"net/http"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
)

var rdb *redis.Client
var db *sql.DB

func main() {
	// Inicializar Redis
	db := config.InitDB()
	rdb := config.InitRedis()

	h := &controllers.Handler{RDB: rdb, DB: db}

	r := chi.NewRouter()

	// Endpoint para que el vendedor envíe su posición
	r.Post("/update-location", h.UpdateLocation)

	r.Get("/nearby", h.Nearby)

	r.Get("/ws", h.WS)
	fmt.Println("🚀 Servidor corriendo en :8080")
	http.ListenAndServe(":8080", r)
}