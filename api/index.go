package handler

import (
	"net/http"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/vercelapi"
)

// Handler is the Vercel Go Function entrypoint. Application code and its
// internal package dependencies remain inside the Go module.
func Handler(w http.ResponseWriter, r *http.Request) {
	vercelapi.Handler(w, r)
}
