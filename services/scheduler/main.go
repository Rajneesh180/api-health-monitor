package main

import (
	"log"
	"time"
)

func main() {
	for {
		log.Println("Scheduler tick — enqueue jobs")
		time.Sleep(10 * time.Second)
	}
}
