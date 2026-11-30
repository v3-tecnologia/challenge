# Telemetry API

API em Go que recebe giroscópio, GPS e fotos enviados pelo celular do motorista, guarda tudo no Postgres e expõe os dados para consulta. Resolve o [desafio de Cloud/Backend da V3](https://github.com/v3-tecnologia/challenge/blob/main/CLOUD.md).

As escritas passam por uma fila (NATS JetStream): a API valida, publica e responde `202`; um consumidor grava no banco e, no caso das fotos, compara o rosto com fotos anteriores do mesmo aparelho usando o AWS Rekognition.

## Rodando

```bash
docker compose up -d --build
```

Sobe a API (`:8080`), o Postgres e o NATS. Para subir também Prometheus, Grafana e Jaeger:

```bash
OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4318 docker compose --profile monitoring up -d --build
```

| Serviço | URL |
|---|---|
| API | http://localhost:8080 |
| Documentação (Swagger) | http://localhost:8080/docs |
| Prometheus | http://localhost:9090 |
| Grafana | http://localhost:3000 |
| Jaeger | http://localhost:16686 |

Exemplo:

```bash
curl -X POST localhost:8080/telemetry/gps -H 'Content-Type: application/json' \
  -d "{\"device_id\":\"AA:BB:CC:DD:EE:FF\",\"latitude\":-23.55,\"longitude\":-46.63,\"timestamp\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}"

curl "localhost:8080/telemetry/gps?device_id=AA:BB:CC:DD:EE:FF"
```

## Endpoints

| Método | Rota | Descrição |
|---|---|---|
| POST | `/telemetry/gyroscope` | Leitura do giroscópio (`x`, `y`, `z`) |
| POST | `/telemetry/gps` | Posição (`latitude`, `longitude`) |
| POST | `/telemetry/photo` | Foto em base64 (JPEG ou PNG, até 5 MiB) |
| GET | `/telemetry/gyroscope`, `/gps`, `/photo` | Listagem com `device_id`, `from`, `to`, `limit` |
| GET | `/telemetry/photo/{id}` | Imagem |
| GET | `/healthz`, `/metrics`, `/docs`, `/openapi.yaml` | Operação |

Todo POST exige `device_id` e `timestamp` (RFC 3339). Dado faltando ou inválido retorna `400` com a lista de problemas. O mesmo par `device_id` + `timestamp` enviado duas vezes não duplica.

As escritas são assíncronas: o POST responde `202` depois de validar e enfileirar, sem esperar o banco. Por isso o resultado do reconhecimento facial (`analysis.recognized`, `similarity`, `status`) não vem na resposta do POST. Ele aparece no `GET /telemetry/photo` assim que o consumidor processa a foto Enquanto isso, o `status` é `pending`.

## Configuração

| Variável | Padrão | |
|---|---|---|
| `DATABASE_URL` | `postgres://telemetry:telemetry@localhost:5432/telemetry?sslmode=disable` | Postgres |
| `NATS_URL` | `nats://localhost:4222` | Broker |
| `HTTP_ADDR` | `:8080` | |
| `PHOTO_DIR` | `./data/photos` | Onde as imagens ficam |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `QUEUE_WORKERS` | `2` | Consumidores por fila |
| `QUEUE_RETRY_BACKOFF` | `1s,5s,30s` | Espera entre tentativas. Define o total: n valores = n+1 tentativas |
| `QUEUE_ACK_WAIT` | `30s` | Tempo máximo para processar uma mensagem |
| `FACE_PROVIDER` | `none` | `none` ou `rekognition` |
| `FACE_SIMILARITY_THRESHOLD` | `90` | Similaridade mínima (0 a 100) para considerar o mesmo rosto |
| `FACE_MAX_REFERENCES` | `5` | Quantas fotos anteriores comparar |
| `FACE_CACHE_TTL` / `FACE_CACHE_SIZE` | `24h` / `1000` | Cache das comparações |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | vazio | Liga o tracing quando preenchido |
| `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | | Só com `FACE_PROVIDER=rekognition` |

Valores inválidos impedem a subida, com todos os erros listados.

## Estrutura

```
cmd/api            ponto de entrada, liga as peças
internal/domain    entidades e regras puras
internal/usecase   casos de uso e interfaces (portas)
internal/adapter   api, postgres, natsq, localfs, face
internal/config    leitura das variáveis de ambiente
test/              um teste por módulo + apoio (fake, natsutil)
deploy/            Prometheus, alertas e Grafana
docs/              arquitetura e operação (este arquivo é o guia do projeto)
```

As dependências apontam para dentro: `domain` não importa nada do projeto, `usecase` só conhece `domain`, e os adapters implementam as interfaces definidas em `usecase`. Mais detalhes em [arquitetura.md](arquitetura.md).

## Testes

Precisa de Go 1.26. Os testes de fila sobem um NATS embutido, sem Docker.

```bash
go test ./test/...                                                   # unitários e fila
docker compose up -d db
DATABASE_URL='postgres://telemetry:telemetry@localhost:5433/telemetry?sslmode=disable' \
  go test -tags integration ./test/...                               # inclui Postgres
```

## Contribuindo

1. Rode `gofmt -l .` e `go vet ./...` antes de abrir o PR.
2. Regra de negócio nova vai em `usecase` ou `domain`. Código que fala com o mundo externo (HTTP, banco, fila) vai em `adapter`.
3. Mudou o contrato da API? Atualize `internal/adapter/api/openapi.yaml`.
4. O CI roda gofmt, vet e testes com `-race` (incluindo integração), publica a imagem no GHCR e faz deploy por SSH quando os segredos `DEPLOY_HOST`, `DEPLOY_USER` e `DEPLOY_KEY` estão configurados. Sem eles, o passo de deploy é ignorado.

Operação, backup e troubleshooting: [operacao.md](operacao.md).
