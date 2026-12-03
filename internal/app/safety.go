package app

import "net/http"

// ServeSafetyStatus is the memory-only final shutdown receipt. The main listener
// keeps its existing operator guard after all file-using services have joined.
func (r *Runtime) ServeSafetyStatus(w http.ResponseWriter, request *http.Request) {
	if !r.operatorAuthorized(request) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	r.safety.ReadStatus(w, request)
}
