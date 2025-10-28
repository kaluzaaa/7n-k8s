# Kubernetes Demo Application

Prosta aplikacja w Go do demonstracji integracji z Kubernetes.

**GitHub:** [github.com/kaluzaaa/7n-k8s](https://github.com/kaluzaaa/7n-k8s)

## Publiczny obraz Docker

Aplikacja jest dostępna jako gotowy obraz Docker na Docker Hub:

**Docker Hub:** [`lukaszkaluzny/k8s-demo-app:latest`](https://hub.docker.com/r/lukaszkaluzny/k8s-demo-app)

```bash
# Uruchom z Docker
docker run -p 8080:8080 lukaszkaluzny/k8s-demo-app:latest

# Lub użyj w Kubernetes (manifest dostępny w repozytorium)
kubectl apply -f k8s-manifest.yaml
```

**Charakterystyka obrazu:**
- Multistage build (golang:1.25-alpine → alpine:latest)
- Rozmiar: ~33 MB
- Architektura: linux/amd64
- Statyczna kompilacja (CGO_ENABLED=0)

## Uruchomienie

```bash
cd source
go mod download
go run main.go
```

Aplikacja startuje na porcie **8080**.

## Endpointy

### Health Checks

#### Liveness Probe
```bash
curl http://localhost:8080/healthz/live
```
Zwraca `200 OK` jeśli aplikacja żyje, `503` jeśli jest w stanie fail.

#### Readiness Probe
```bash
curl http://localhost:8080/healthz/ready
```
Zwraca `200 OK` jeśli aplikacja jest gotowa, `503` jeśli nie jest gotowa.

### Kontrola Health Checks

#### Wyłącz Liveness na N requestów
```bash
curl -X POST "http://localhost:8080/control/liveness/fail?count=5"
```
Następne 5 wywołań `/healthz/live` zwróci `503`.

#### Wyłącz Readiness na N requestów
```bash
curl -X POST "http://localhost:8080/control/readiness/fail?count=3"
```
Następne 3 wywołania `/healthz/ready` zwróci `503`.

#### Reset stanu aplikacji
```bash
curl -X POST http://localhost:8080/control/reset
```
Resetuje wszystkie liczniki i zwalnia zasoby.

### Obciążenie Zasobów (Skalowanie)

#### Obciąż CPU
```bash
# Obciąż CPU przez 30 sekund (domyślnie)
curl -X POST http://localhost:8080/load/cpu

# Obciąż CPU przez 60 sekund
curl -X POST "http://localhost:8080/load/cpu?duration=60s"
```
Wykorzystuje wszystkie rdzenie CPU przez określony czas.

#### Alokuj Pamięć RAM
```bash
# Alokuj 100 MB na 30 sekund
curl -X POST "http://localhost:8080/load/memory?mb=100&duration=30s"

# Alokuj 500 MB na 2 minuty
curl -X POST "http://localhost:8080/load/memory?mb=500&duration=2m"
```
Alokuje określoną ilość pamięci na określony czas.

### Endpointy Biznesowe (Emulacja Ruchu)

#### Utwórz zamówienie
```bash
curl -X POST http://localhost:8080/api/orders
```
Symuluje utworzenie zamówienia i zwiększa metrykę `app_business_orders_total`.

#### Utwórz użytkownika
```bash
curl -X POST http://localhost:8080/api/users
```
Symuluje utworzenie użytkownika i zwiększa metrykę `app_business_users_total`.

#### Listuj produkty
```bash
curl http://localhost:8080/api/products
```
Zwraca przykładową listę produktów.

### Metryki i Info

#### Metryki Prometheus
```bash
curl http://localhost:8080/metrics
```
Zwraca wszystkie metryki w formacie Prometheus.

#### Informacje o aplikacji
```bash
curl http://localhost:8080/
```
Zwraca JSON z informacjami o aplikacji i dostępnych endpointach.

## Metryki Prometheus

Aplikacja eksportuje następujące metryki:

### Metryki HTTP
- `http_requests_total{method, path, status}` - Całkowita liczba requestów HTTP
- `http_request_duration_seconds{method, path}` - Czas trwania requestów HTTP

### Metryki Health Status
- `app_liveness_status` - Status liveness (0=down, 1=up)
- `app_readiness_status` - Status readiness (0=not ready, 1=ready)

### Metryki Zasobów
- `app_cpu_load_active` - Czy CPU load jest aktywny (0=nie, 1=tak)
- `app_memory_allocated_bytes` - Sztucznie przydzielona pamięć w bajtach

### Metryki Biznesowe
- `app_business_orders_total` - Całkowita liczba utworzonych zamówień
- `app_business_users_total` - Całkowita liczba utworzonych użytkowników
- `app_business_operation_duration_seconds{operation}` - Czas trwania operacji biznesowych

## Przykładowe Scenariusze Demonstracyjne

### Demonstracja Liveness Probe
```bash
# Skonfiguruj aplikację do failowania liveness przez 5 razy
curl -X POST "http://localhost:8080/control/liveness/fail?count=5"

# Sprawdź liveness kilka razy
curl http://localhost:8080/healthz/live  # 503
curl http://localhost:8080/healthz/live  # 503
curl http://localhost:8080/healthz/live  # 503
curl http://localhost:8080/healthz/live  # 503
curl http://localhost:8080/healthz/live  # 503
curl http://localhost:8080/healthz/live  # 200 OK
```

### Demonstracja Horizontal Pod Autoscaling (HPA)

#### Test obciążenia CPU
```bash
# Uruchom obciążenie CPU
curl -X POST "http://localhost:8080/load/cpu?duration=5m"

# W osobnym terminalu obserwuj metryki
watch -n 1 "curl -s http://localhost:8080/metrics | grep app_cpu_load_active"
```

#### Test alokacji pamięci
```bash
# Alokuj 1 GB pamięci na 3 minuty
curl -X POST "http://localhost:8080/load/memory?mb=1000&duration=3m"

# Sprawdź metryki pamięci
curl -s http://localhost:8080/metrics | grep app_memory_allocated_bytes
```

### Demonstracja Metryk Biznesowych

#### Generowanie ruchu aplikacyjnego
```bash
# Skrypt do generowania ruchu
for i in {1..100}; do
  curl -X POST http://localhost:8080/api/orders &
  curl -X POST http://localhost:8080/api/users &
  curl http://localhost:8080/api/products &
done
wait

# Sprawdź metryki
curl -s http://localhost:8080/metrics | grep app_business
```

### Demonstracja Scrapowania Prometheus
```bash
# Sprawdź endpoint metrics
curl http://localhost:8080/metrics

# Wszystkie metryki aplikacji
curl -s http://localhost:8080/metrics | grep "^app_"

# Histogram czasu operacji biznesowych
curl -s http://localhost:8080/metrics | grep app_business_operation_duration
```

## Testowanie Obciążenia i HPA

### Pobranie IP Load Balancera (Kubernetes)

```bash
# Pobierz external IP serwisu
export LB_IP=$(kubectl get service k8s-demo-app -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
echo "Load Balancer IP: $LB_IP"
```

### Test Obciążenia CPU (HPA Autoscaling)

**Metoda 1: Użyj wbudowanego endpointu /load/cpu**

Najłatwiejsza metoda - aplikacja sama obciąży swoje CPU:

```bash
# Uruchom obciążenie CPU na 5 minut (zalecane do testowania HPA)
for i in {1..10}; do
  curl -X POST "http://$LB_IP/load/cpu?duration=5m" &
done

# Obserwuj HPA w czasie rzeczywistym
kubectl get hpa k8s-demo-app-hpa -w

# W osobnym terminalu obserwuj pody
kubectl get pods -l app=k8s-demo-app -w
```

**Co się stanie:**
- CPU wzrośnie powyżej 50% (target w HPA)
- HPA automatycznie zwiększy liczbę replik (min: 2, max: 10)
- Jeśli klaster nie ma wystarczających zasobów, Cluster Autoscaler doda nowe node'y
- Po zakończeniu obciążenia (5 min), HPA poczeka 5 minut (stabilizationWindowSeconds) i zacznie skalować w dół

### Test Obciążenia Pamięci (HPA Autoscaling)

```bash
# Alokuj 150 MB pamięci na każdym podzie przez 5 minut
for i in {1..5}; do
  curl -X POST "http://$LB_IP/load/memory?mb=150&duration=5m" &
done

# Obserwuj HPA
kubectl get hpa k8s-demo-app-hpa -w
```

### Test Obciążenia HTTP (Apache Bench)

**Metoda 2: Generowanie ruchu HTTP z Apache Bench**

Wymaga zainstalowanego `ab` (Apache Bench):

```bash
# Test podstawowy - 10000 requestów, 50 równoczesnych połączeń
ab -n 10000 -c 50 http://$LB_IP/

# Test intensywny - 100000 requestów, 200 równoczesnych połączeń
ab -n 100000 -c 200 http://$LB_IP/

# Test endpointu biznesowego (POST)
ab -n 10000 -c 100 -p /dev/null -T application/json -m POST http://$LB_IP/api/orders
```

### Test Obciążenia z Bash Loop

**Metoda 3: Prosty bash loop**

```bash
# Generowanie ciągłego ruchu przez 5 minut
timeout 5m bash -c 'while true; do
  for i in {1..100}; do
    curl -s http://$LB_IP/api/orders &
    curl -s http://$LB_IP/api/users &
    curl -s http://$LB_IP/api/products &
  done
  wait
done'

# Obserwuj HPA
kubectl get hpa k8s-demo-app-hpa -w
```

### Monitorowanie podczas testu

Otwórz kilka terminali i uruchom równolegle:

```bash
# Terminal 1: Obserwuj HPA
watch -n 2 "kubectl get hpa k8s-demo-app-hpa"

# Terminal 2: Obserwuj pody
watch -n 2 "kubectl get pods -l app=k8s-demo-app"

# Terminal 3: Obserwuj node'y (Cluster Autoscaler)
watch -n 5 "kubectl get nodes"

# Terminal 4: Sprawdź metryki CPU/Memory
watch -n 2 "kubectl top pods -l app=k8s-demo-app"
```

### Weryfikacja wyników testu

```bash
# Sprawdź current metryki HPA
kubectl get hpa k8s-demo-app-hpa

# Sprawdź historię skalowania
kubectl describe hpa k8s-demo-app-hpa

# Sprawdź logi podów
kubectl logs -l app=k8s-demo-app --tail=50

# Sprawdź metryki Prometheus
curl -s http://$LB_IP/metrics | grep -E "^(app_cpu_load_active|app_memory_allocated_bytes|http_requests_total)"
```

### Sprzątanie po teście

```bash
# Reset stanu aplikacji
curl -X POST http://$LB_IP/control/reset

# Opcjonalnie: skaluj ręcznie deployment do min replicas
kubectl scale deployment k8s-demo-app --replicas=2
```

### Oczekiwane zachowanie HPA

**Podczas wzrostu obciążenia:**
- HPA wykrywa CPU > 50% (lub Memory > 70%)
- Rozpoczyna scale-up zgodnie z polityką:
  - Max: 100% wzrost (2x) lub +2 pody na 30s
  - Brak stabilization window dla scale-up (natychmiastowa reakcja)

**Podczas spadku obciążenia:**
- HPA czeka 5 minut (stabilizationWindowSeconds: 300)
- Rozpoczyna scale-down:
  - Max: 50% redukcja na 60s
  - Stopniowe zmniejszanie liczby replik

**Cluster Autoscaler:**
- Jeśli pody są w stanie `Pending` z powodu braku zasobów
- Automatycznie dodaje nowe node'y do klastra
- Po zmniejszeniu obciążenia usuwa nieużywane node'y (po ~10 min)

## Logowanie

Wszystkie logi są wypisywane na **stdout** w formacie **JSON** (structured logging):

```json
{"time":"2024-01-15T10:30:45.123Z","level":"INFO","msg":"HTTP request","method":"GET","path":"/healthz/live","status":200,"duration_ms":1,"remote_addr":"127.0.0.1:54321"}
```

## Graceful Shutdown

Aplikacja obsługuje graceful shutdown na sygnały `SIGINT` i `SIGTERM`:

```bash
# Wyślij SIGTERM
kill -TERM <pid>
```

Aplikacja dokończy obsługę aktualnych requestów (timeout 30s) przed zamknięciem.

## Testowanie z Kubernetes

### Przykładowy Pod z Health Checks

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: k8s-demo-app
spec:
  containers:
  - name: app
    image: lukaszkaluzny/k8s-demo-app:latest
    ports:
    - containerPort: 8080
    livenessProbe:
      httpGet:
        path: /healthz/live
        port: 8080
      initialDelaySeconds: 3
      periodSeconds: 10
    readinessProbe:
      httpGet:
        path: /healthz/ready
        port: 8080
      initialDelaySeconds: 5
      periodSeconds: 5
```

### Przykładowy HPA (Horizontal Pod Autoscaler)

```yaml
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: k8s-demo-app-hpa
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: k8s-demo-app
  minReplicas: 2
  maxReplicas: 10
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 50
  - type: Resource
    resource:
      name: memory
      target:
        type: Utilization
        averageUtilization: 70
```

### Przykładowy ServiceMonitor dla Prometheus

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: k8s-demo-app
spec:
  selector:
    matchLabels:
      app: k8s-demo-app
  endpoints:
  - port: http
    path: /metrics
    interval: 15s
```

## Budowanie

### Budowanie lokalnie (Go)

```bash
cd source
go build -o k8s-demo-app main.go
./k8s-demo-app
```

### Budowanie obrazu Docker

```bash
cd source

# Build dla pojedynczej architektury (lokalny test)
docker build -t lukaszkaluzny/k8s-demo-app:latest .

# Build i push dla amd64 (dla Kubernetes)
docker buildx build --platform linux/amd64 -t lukaszkaluzny/k8s-demo-app:latest --push .

# Multi-arch build (opcjonalnie)
docker buildx build --platform linux/amd64,linux/arm64 -t lukaszkaluzny/k8s-demo-app:latest --push .
```

**Uwaga:** Obraz jest już dostępny publicznie na Docker Hub: `lukaszkaluzny/k8s-demo-app:latest`

## Wymagania

- Go 1.25 lub nowszy
- Brak zewnętrznych zależności poza `prometheus/client_golang`
- Docker (opcjonalnie, do budowania obrazu)

## Funkcje

- ✅ Liveness probe z możliwością symulowania failów
- ✅ Readiness probe z możliwością symulowania failów
- ✅ Sztyczne obciążenie CPU (do testowania HPA)
- ✅ Sztuczna alokacja pamięci (do testowania HPA)
- ✅ Metryki Prometheus (HTTP, health, zasoby, biznesowe)
- ✅ Endpointy biznesowe do emulacji ruchu
- ✅ Structured logging (JSON) na stdout
- ✅ Graceful shutdown
- ✅ Idiomatyczny Go kod
