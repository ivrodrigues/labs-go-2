package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
)

var (
	cepRe = regexp.MustCompile(`^\d{8}$`)
)

// Error definitions
var (
	ErrMethodNotAllowed    = fmt.Errorf("method not allowed")
	ErrInvalidRequest      = fmt.Errorf("invalid request")
	ErrInvalidZipcode      = fmt.Errorf("invalid zipcode")
	ErrZipcodeNotFound     = fmt.Errorf("can not find zipcode")
	ErrInternalServerError = fmt.Errorf("internal server error")
)

type CEPRequest struct {
	CEP string `json:"cep"`
}

type ViaCEPResponse struct {
	Localidade string `json:"localidade"`
	Erro       bool   `json:"erro"`
}

type WeatherAPIResponse struct {
	Current struct {
		TempC float64 `json:"temp_c"`
	} `json:"current"`
}

type Response struct {
	City  string  `json:"city"`
	TempC float64 `json:"temp_C"`
	TempF float64 `json:"temp_F"`
	TempK float64 `json:"temp_K"`
}

type Server struct {
	client *http.Client
	tracer trace.Tracer
	apiKey string
}

func NewServer(apiKey string) *Server {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	return &Server{
		client: &http.Client{Transport: otelhttp.NewTransport(tr)},
		tracer: otel.Tracer("service-b"),
		apiKey: apiKey,
	}
}

func initTracer() *sdktrace.TracerProvider {
	ctx := context.Background()
	endpoint := "http://otel-collector:4318"

	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpoint(endpoint), otlptracehttp.WithInsecure())
	if err != nil {
		log.Fatalf("failed to create OTLP exporter: %v", err)
	}
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName("service-b"),
			semconv.ServiceVersion("1.0.0"),
		),
	)
	if err != nil {
		log.Fatalf("failed to create resource: %v", err)
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	return tp
}

func main() {
	apiKey := os.Getenv("WEATHER_API_KEY")
	if apiKey == "" {
		log.Fatal("WEATHER_API_KEY environment variable is required")
	}
	tp := initTracer()
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}()

	server := NewServer(apiKey)
	mux := http.NewServeMux()
	mux.HandleFunc("/weather", server.handleWeather)
	handler := otelhttp.NewHandler(mux, "service-b-server")
	log.Println("Service B listening on :8081")
	if err := http.ListenAndServe(":8081", handler); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

func (s *Server) handleWeather(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.handleError(w, ErrMethodNotAllowed, http.StatusMethodNotAllowed)
		return
	}

	var req CEPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.handleError(w, ErrInvalidRequest, http.StatusBadRequest)
		return
	}

	if !cepRe.MatchString(req.CEP) {
		s.handleError(w, ErrInvalidZipcode, http.StatusUnprocessableEntity)
		return
	}

	ctx := r.Context()

	city, err := s.fetchCity(ctx, req.CEP)
	if err != nil {
		if err == ErrZipcodeNotFound {
			s.handleError(w, err, http.StatusNotFound)
			return
		}
		s.handleError(w, err, http.StatusInternalServerError)
		return
	}

	tempC, err := s.fetchTemperature(ctx, city)
	if err != nil {
		s.handleError(w, err, http.StatusInternalServerError)
		return
	}

	tempF := tempC*1.8 + 32
	tempK := tempC + 273

	resp := Response{
		City:  city,
		TempC: tempC,
		TempF: tempF,
		TempK: tempK,
	}
	s.writeJSON(w, http.StatusOK, resp)
}

func (s *Server) fetchCity(ctx context.Context, cep string) (string, error) {
	ctx, span := s.tracer.Start(ctx, "fetch-cep")
	defer span.End()

	url := fmt.Sprintf("https://viacep.com.br/ws/%s/json/", cep)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("%w: failed to create request: %v", ErrInternalServerError, err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: failed to fetch cep: %v", ErrInternalServerError, err)
	}
	defer resp.Body.Close()

	var viaResp ViaCEPResponse
	if err := json.NewDecoder(resp.Body).Decode(&viaResp); err != nil {
		return "", fmt.Errorf("%w: failed to decode via cep response: %v", ErrInternalServerError, err)
	}

	if viaResp.Erro {
		return "", ErrZipcodeNotFound
	}

	span.SetAttributes(attribute.String("cep", cep), attribute.String("city", viaResp.Localidade))
	return viaResp.Localidade, nil
}

func (s *Server) fetchTemperature(ctx context.Context, city string) (float64, error) {
	ctx, span := s.tracer.Start(ctx, "fetch-weather")
	defer span.End()

	formattedCity := url.QueryEscape(city)
	url := fmt.Sprintf("http://api.weatherapi.com/v1/current.json?key=%s&q=%s", s.apiKey, formattedCity)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0, fmt.Errorf("%w: failed to create request: %v", ErrInternalServerError, err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: failed to fetch temperature: %v", ErrInternalServerError, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("%w: weather api error: %d", ErrInternalServerError, resp.StatusCode)
	}

	var weatherResp WeatherAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&weatherResp); err != nil {
		return 0, fmt.Errorf("%w: failed to decode weather response: %v", ErrInternalServerError, err)
	}

	span.SetAttributes(attribute.String("city", city), attribute.Float64("temp_c", weatherResp.Current.TempC))
	return weatherResp.Current.TempC, nil
}

func (s *Server) handleError(w http.ResponseWriter, err error, statusCode int) {
	log.Printf("error: %v", err)
	http.Error(w, err.Error(), statusCode)
}

func (s *Server) writeJSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		s.handleError(w, fmt.Errorf("failed to write json response: %v", err), http.StatusInternalServerError)
	}
}
