package fake

import (
	"maps"
	"net/http"
	"net/http/httptest"
)

// Routes of the REST subset a fault can name: the patterns the twin serves them under.
const (
	RouteOpenPR = "POST /repos/{owner}/{repo}/pulls"
	RouteGetPR  = "GET /repos/{owner}/{repo}/pulls/{n}"
	RouteMerge  = "PUT /repos/{owner}/{repo}/pulls/{n}/merge"
	RouteChecks = "GET /repos/{owner}/{repo}/commits/{sha}/check-runs"
)

// Fault makes the Nth call of a route (counted from 1 over the twin's life) answer 502 Bad
// Gateway once, as a code host that drops a request does. With Lost the twin does the work first
// and only the reply is lost, as when the connection breaks after GitHub acted.
type Fault struct {
	Route string
	N     int
	Lost  bool
}

// Inject arms f.
func (s *Server) Inject(f Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = append(s.faults, f)
}

// Fired lists the armed faults that have fired, in order.
func (s *Server) Fired() []Fault {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Fault(nil), s.fired...)
}

// Succeeded counts the calls of a route the twin answered with a 2xx, faults left out.
func (s *Server) Succeeded(route string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.okCalls[route]
}

// faulty counts the calls of each route of mux and fires the armed faults.
func (s *Server) faulty(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, route := mux.Handler(r)
		s.mu.Lock()
		if s.calls == nil {
			s.calls, s.okCalls = map[string]int{}, map[string]int{}
		}
		s.calls[route]++
		fault, armed := Fault{}, false
		for i, f := range s.faults {
			if f.Route == route && f.N == s.calls[route] {
				fault, armed = f, true
				s.faults = append(s.faults[:i], s.faults[i+1:]...)
				s.fired = append(s.fired, f)
				break
			}
		}
		s.mu.Unlock()
		if armed && !fault.Lost {
			reply(w, http.StatusBadGateway, map[string]string{"message": "Server Error"})
			return
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		if rec.Code/100 == 2 {
			s.mu.Lock()
			s.okCalls[route]++
			s.mu.Unlock()
		}
		if armed {
			reply(w, http.StatusBadGateway, map[string]string{"message": "Server Error"})
			return
		}
		maps.Copy(w.Header(), rec.Header())
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	})
}
