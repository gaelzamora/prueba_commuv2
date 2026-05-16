package config

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"github.com/redis/go-redis/v9"
)

var DB *sql.DB
var RDB *redis.Client

func InitDB() *sql.DB {
	// Cadena de conexión (DSN)
	connStr := os.Getenv("POSTGRES_CONN")

	var err error
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Error conectando a Postgres: %v", err)
	}

	// Comprobar la conexión
	if err = db.Ping(); err != nil {
		log.Fatalf("Error haciendo ping a Postgres: %v", err)
	}
	fmt.Println("🐘 Conectado a PostgreSQL exitosamente.")

	// Crear la tabla si no existe
	createTableSQL := `
	CREATE TABLE IF NOT EXISTS vendors (
		id VARCHAR(50) PRIMARY KEY,
		name VARCHAR(100) NOT NULL,
		category VARCHAR(50),
		rating DECIMAL(3,2)
	);`

	_, err = db.Exec(createTableSQL)
	if err != nil {
		log.Fatalf("Error creando tabla: %v", err)
	}
	fmt.Println("✅ Tabla 'vendors' lista.")

	return db
}

func InitRedis() *redis.Client {
	redisURL := os.Getenv("REDIS_URL") 
	var opt *redis.Options
	var err error

	if redisURL != "" {
		// Si estamos en Render, parseamos la URL completa segura
		opt, err = redis.ParseURL(redisURL)
		if err != nil {
			log.Fatalf("Error al parsear la URL de Redis de Render: %v", err)
		}
	} else {
		// Fallback para tu entorno local con Docker Compose
		// Si estás corriendo Go fuera de Docker, puedes cambiar "cache:6379" por "localhost:6379"
		opt = &redis.Options{
			Addr: "cache:6379", 
		}
	}

	rdb := redis.NewClient(opt)

	return rdb
}