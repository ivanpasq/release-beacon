// Beacon: a tiny web service that tells you which release runs where.
//
// It exists to make promotions visible: every page shows the image version,
// the config-driven colour, the Kargo stage, the region and the Freight that
// put it there.
package main

import (
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"os"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

type info struct {
	Version     string `json:"version"`
	Stage       string `json:"stage"`
	Region      string `json:"region"`
	Color       string `json:"color"`
	Freight     string `json:"freight"`
	NewGreeting bool   `json:"newGreeting"`
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func currentInfo() info {
	return info{
		Version:     version,
		Stage:       env("BEACON_STAGE", "unknown"),
		Region:      env("BEACON_REGION", "unknown"),
		Color:       env("BEACON_COLOR", "#2563eb"),
		Freight:     env("BEACON_FREIGHT", "n/a"),
		NewGreeting: os.Getenv("BEACON_FEATURE_NEW_GREETING") == "true",
	}
}

var page = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>beacon {{.Version}} @ {{.Stage}}</title>
<meta http-equiv="refresh" content="5">
<style>
 body{margin:0;height:100vh;display:flex;align-items:center;justify-content:center;
      font-family:system-ui,sans-serif;background:{{.Color}};color:#fff}
 .card{background:rgba(0,0,0,.35);padding:2.5rem 3.5rem;border-radius:1rem;text-align:center}
 h1{font-size:4rem;margin:0} p{font-size:1.4rem;margin:.4rem 0} code{opacity:.8}
</style></head>
<body><div class="card">
 <h1>version {{.Version}}</h1>
 <p>stage <b>{{.Stage}}</b> · region <b>{{.Region}}</b></p>
 <p><code>freight {{.Freight}}</code></p>
</div></body></html>`))

func main() {
	mux := http.NewServeMux()

	// Liveness/readiness: always fine, so a broken feature does not stop the rollout by itself.
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("/api/info", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(currentInfo())
	})

	// The business endpoint. The "new greeting" feature flag ships a bug on purpose:
	// pods stay healthy, but the API answers 500. Only a functional test catches it.
	mux.HandleFunc("/api/hello", func(w http.ResponseWriter, _ *http.Request) {
		if currentInfo().NewGreeting {
			http.Error(w, "new greeting not implemented yet", http.StatusInternalServerError)
			return
		}
		w.Write([]byte("hello from beacon " + version + "\n"))
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		page.Execute(w, currentInfo())
	})

	addr := ":" + env("PORT", "8080")
	log.Printf("beacon %s listening on %s", version, addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
