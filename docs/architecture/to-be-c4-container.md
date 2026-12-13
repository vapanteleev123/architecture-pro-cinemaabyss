# To-Be архитектура «Кинобездна» (C4 Container)

Контейнерная диаграмма (C4 Level 2) целевой системы после выделения доменов, внедрения API Gateway и событийной интеграции.

## Домены

| Домен | Контейнер | Ответственность |
| --- | --- | --- |
| Единая точка входа | **API Gateway (Proxy)** | Маршрутизация REST-запросов, паттерн Strangler Fig, постепенный перенос трафика по feature flag (`GRADUAL_MIGRATION`, `MOVIES_MIGRATION_PERCENT`) |
| Фильмы / метаданные | **Movies Service** | Метаданные фильмов, жанры, актёры, рейтинги |
| Пользователи и биллинг (пока в монолите) | **Monolith** | Пользователи, аутентификация, платежи, подписки, скидки; дальше — кандидаты на выделение |
| События | **Events Service** | Приём API-событий User/Payment/Movie, публикация в Kafka и обработка (consumer) |
| Данные | **PostgreSQL** | Персистентное хранение сущностей сервисов |
| Интеграционная шина | **Kafka** | Асинхронный обмен доменными событиями между сервисами |

## Интеграционное взаимодействие

1. Клиенты (ноутбуки, смарт ТВ, мобильные) обращаются **только** к API Gateway по HTTPS/REST.
2. Gateway синхронно проксирует:
   - `/api/movies*` → Movies Service или Monolith (по проценту миграции);
   - `/api/events*` → Events Service;
   - остальные домены → Monolith.
3. Events Service пишет события в топики Kafka (`movie-events`, `user-events`, `payment-events`) и читает их для дальнейшей обработки/логирования.
4. Внешние системы остаются за границами платформы:
   - платёжная система — через Monolith;
   - рекомендательная система — через брокер (RabbitMQ на стороне партнёра);
   - онлайн-кинотеатры и S3 — источники/хранилище контента.

## Диаграмма контейнеров (C4)

```mermaid
C4Container
title Container diagram — Кинобездна To-Be

Person(user, "Пользователь", "Ноутбуки, смарт ТВ, мобильные устройства")

System_Boundary(kb, "Система «Кинобездна»") {
    Container(gateway, "API Gateway (Proxy)", "Go", "Единая точка вызова. Strangler Fig: маршрутизация и процентная миграция трафика")
    Container(movies, "Movies Service", "Go", "Домен метаданных фильмов: каталог, жанры, рейтинги")
    Container(monolith, "Monolith", "Go", "Пользователи, платежи, подписки, скидки (пока не выделены)")
    Container(events, "Events Service", "Go", "Producer/Consumer доменных событий")
    ContainerDb(postgres, "PostgreSQL", "RDBMS", "Хранение данных монолита и микросервисов")
    ContainerQueue(kafka, "Apache Kafka", "Message broker", "Асинхронная интеграция сервисов")
}

System_Ext(pay, "Платёжная система", "Внешний провайдер оплаты")
System_Ext(rec, "Рекомендательная система", "Подборки контента (RabbitMQ)")
System_Ext(ott, "Онлайн-кинотеатры", "Внешние источники контента")
System_Ext(s3, "Object Storage (S3)", "Хранение медиафайлов")

Rel(user, gateway, "HTTPS / REST API")
Rel(gateway, movies, "HTTP: /api/movies")
Rel(gateway, monolith, "HTTP: users, payments, subscriptions")
Rel(gateway, events, "HTTP: /api/events")
Rel(movies, postgres, "SQL")
Rel(monolith, postgres, "SQL")
Rel(events, kafka, "Produce / Consume")
Rel(monolith, pay, "Синхронные вызовы оплаты")
Rel(monolith, rec, "События / запросы рекомендаций")
Rel(monolith, ott, "Интеграция контента")
Rel(monolith, s3, "Чтение/запись медиа")

UpdateLayoutConfig($c4ShapeInRow="3", $c4BoundaryInRow="1")
```

## PlantUML / draw.io

- PlantUML (C4-PlantUML): [to-be-c4-container.puml](./to-be-c4-container.puml)
- diagrams.net: [to-be-c4-container.drawio](./to-be-c4-container.drawio)

Открыть `.drawio` можно в [diagrams.net](https://app.diagrams.net/) или в VS Code / Cursor с расширением Draw.io Integration.
