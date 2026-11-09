package main

import (
	"log"
	"net/url"
	"os"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func publicOrigin() string {
	value := env("PUBLIC_ORIGIN", "http://localhost:8080")
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		log.Fatal("PUBLIC_ORIGIN 必须是无路径的 http(s) 来源地址")
	}
	return value
}
