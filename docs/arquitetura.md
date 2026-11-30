# Arquitetura

## Visão geral

```mermaid
flowchart LR
    App[Celular] -->|POST| API
    subgraph Servico[telemetry-api]
        API[HTTP API] -->|valida e publica| Q[(NATS JetStream)]
        Q --> W[Consumidores]
        W --> PG[(Postgres)]
        W --> Face[Análise facial]
        API -->|GET| PG
    end
    API -.->|foto| FS[(Disco)]
    W -.->|lê foto| FS
    Face -->|CompareFaces| AWS[Rekognition]
    Q -->|esgotou tentativas| DLQ[(DLQ)]
```

## Fluxo de uma escrita

```mermaid
sequenceDiagram
    participant C as Celular
    participant A as API
    participant N as NATS
    participant W as Consumidor
    participant D as Postgres
    C->>A: POST /telemetry/gps
    A->>A: valida (400 se inválido)
    A->>N: publica em telemetry.gps
    A-->>C: 202 accepted
    N->>W: entrega
    W->>D: INSERT ... ON CONFLICT
    alt erro temporário
        W->>N: nak com espera (1s, 5s, 30s)
    else sem sucesso após 4 tentativas
        W->>N: publica em dlq.telemetry.gps
    end
```

Para fotos, a API grava o arquivo em disco antes de publicar e a mensagem leva só a referência, já que uma foto pode ter até 5 MiB.

## Camadas

| Pacote | Papel | Depende de |
|---|---|---|
| `domain` | Entidades, filtros, erros | nada |
| `usecase` | Validação, orquestração, análise de fotos, interfaces | `domain` |
| `adapter/api` | HTTP, JSON, métricas e tracing de requisição | `usecase`, `domain` |
| `adapter/postgres` | Repositórios e migrations (goose) | `domain` |
| `adapter/natsq` | Publicação, consumo, retry e DLQ | `domain` |
| `adapter/localfs` | Armazenamento de imagens | `domain` |
| `adapter/face` | Rekognition e cache | `domain`, `usecase` |

`cmd/api/main.go` é o único lugar que conhece todas as peças.

## Decisões

**Fila para tudo.** O POST não espera o banco nem o Rekognition.

**Idempotência em duas camadas.** O NATS descarta mensagens com o mesmo ID em 2 minutos (`tipo|device_id|timestamp`), e o banco tem `UNIQUE (device_id, timestamp)` com `ON CONFLICT`. Reentrega do broker ou reenvio do celular não duplicam.

**Retry e DLQ no consumidor.** Erro temporário volta com espera crescente. Mensagem malformada ou inválida vai direto para a DLQ, sem retry. A DLQ guarda o payload original e, nos cabeçalhos, `X-Error`, `X-Attempts` e `X-Original-Subject`.

**Reconhecimento facial.** Cada foto é comparada, da mais nova para a mais antiga, com até 5 fotos anteriores do mesmo aparelho, parando no primeiro match. As comparações vão para um cache LRU com TTL, indexado pelo par de hashes das imagens. Se o Rekognition falhar, a foto já está salva e a mensagem é reprocessada.

**Foto em disco, não no banco.** O arquivo é nomeado pelo SHA-256 do conteúdo, então o mesmo arquivo não é gravado duas vezes.

## Observabilidade

| | Como |
|---|---|
| Métricas | `/metrics` (Prometheus): requisições, latência, mensagens por fila e resultado, cache |
| Logs | JSON em stdout, com `request_id` e `trace_id` |
| Tracing | OpenTelemetry. O contexto atravessa a fila nos cabeçalhos da mensagem, então `POST` → `publish` → `consume` ficam no mesmo trace |
| Alertas | Regras em `deploy/alerts.yml` |
