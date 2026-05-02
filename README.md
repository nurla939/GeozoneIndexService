# GeoZoneIndexService

Сервис хранения пользовательских геозон (полигонов) и быстрого запроса:
`(user_id, lat, lon) -> [zone_id...]`

## Координаты

Типы зон

type — int:

1 — polygon

2 — circle

Круг при создании автоматически преобразуется в полигон (64 сегмента)
и индексируется как обычная геозона.

- Полигон задаётся в формате GeoJSON порядка: **[lon, lat]**
- Query принимает параметры:
  - `lat` = широта
  - `lon` = долгота

---

## Как запустить

### 1) Конфиг (опционально)
Файл: `config/config.yaml`

Пример минимального:
```yaml
log:
  debug: true
  format: text
  file:
    enabled: true
    path: app.log

server:
  host: 0.0.0.0
  port: 8080
```
Если файла нет — используются defaults:

server: 0.0.0.0:8080

log: json, info, app.log

## Запуск
go run ./cmd/demo

---

HTTP API



1) Create zone

POST /users/:user_id/zones

Body polygon (GeoJSON order [lon, lat]):
```
{
"zone_id": "z100",
"type": 2,
"polygon": [
[69.20, 42.30],
[69.25, 42.30],
[69.25, 42.35],
[69.20, 42.35]
]
}
```
Body circle (automatically converted to polygon):
```
{
"zone_id": "z200",
"type": 1,
"polygon": [69.23, 42.33],
"radius": 1000
}
```
cURL:
```
curl -X POST "http://localhost:8080/users/u1/zones" \
-H "Content-Type: application/json" \
-d '{
"zone_id":"z100",
"polygon":[
[69.20,42.30],
[69.25,42.30],
[69.25,42.35],
[69.20,42.35]
]
}'
```


Response 201:
````
{"zone_id":"z100"}
````
2) Update zone

PUT /users/:user_id/zones/:zone_id

Body polygon:
````
{
"type": 2,
"polygon": [
[69.21, 42.31],
[69.26, 42.31],
[69.26, 42.36],
[69.21, 42.36]
]
}
````
Body circle:
```
{
"type": 1,
"center": [69.24, 42.34],
"radius": 1500
}
```

cURL:
````
curl -X PUT "http://localhost:8080/users/u1/zones/z100" \
-H "Content-Type: application/json" \
-d '{
"type": 2,
"polygon":[
[69.21,42.31],
[69.26,42.31],
[69.26,42.36],
[69.21,42.36]
]
}'
````

Response 200:
````
{"status":"ok"}
````
3) Delete zone

DELETE /users/:user_id/zones/:zone_id

cURL:
````
curl -X DELETE "http://localhost:8080/users/u1/zones/z100"
````

Response 200:
````
{"status":"ok"}
````
4) Query zones containing point

GET /users/:user_id/zones/contains?lat=...&lon=...

cURL:
````
curl "http://localhost:8080/users/u1/zones/contains?lat=42.33&lon=69.23"
````

Response 200:
````
{"zones":["z100","z200"]}
````

---

## Logging

Logger: slog (json / text)

Inside the service there are detailed debug logs for:

zone add / update / delete

geohash index build (levels p1..p6)

query pipeline (accepted/candidates + final point-in-polygon check)

If log.debug=true → log level is automatically forced to debug.