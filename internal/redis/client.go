package redis

import (
	"context"
	"os"

	"github.com/redis/go-redis/v9"
)

var Client *redis.Client
var LuaSHA string

func Init() error {
	Client = redis.NewClient(&redis.Options{
		Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
		Password: getEnv("REDIS_PASSWORD", ""),
		DB:       0,
	})

	if err := Client.Ping(context.Background()).Err(); err != nil {
		return err
	}

	return loadScripts()
}

func loadScripts() error {
	script, err := os.ReadFile("internal/redis/scripts/token_bucket.lua")
	if err != nil {
		return err
	}

	sha, err := Client.ScriptLoad(context.Background(), string(script)).Result()
	if err != nil {
		return err
	}

	LuaSHA = sha
	return nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
