package main

import (
	"log"
	"net/http"

	"theater-costume/internal/httpapi"
	"theater-costume/internal/service"
	"theater-costume/internal/store"
)

func main() {
	memStore := store.NewMemoryStore()
	svc := service.NewService(memStore)
	handler := httpapi.NewHandler(svc)

	log.Println("剧场服装洗护流转服务启动，监听 :8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatal(err)
	}
}
