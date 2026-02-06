package main

import (
	"log"
	"net/http"
	"time"
)

func check(url string) {
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		log.Println("Unhealthy:", err)
		return
	}
	defer resp.Body.Close()
	log.Println("Status Code:", resp.StatusCode)
}

func main() {
	for {
		check("https://google.com")
		time.Sleep(15 * time.Second)
	}
}
