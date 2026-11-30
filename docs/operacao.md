# Operação

## Comandos

```bash
docker compose ps
docker compose logs -f api
docker compose up -d --build api
docker compose down          # mantém os dados
docker compose down -v       # apaga banco, fotos e fila
```

O banco é migrado quando a API sobe. Ao receber SIGTERM, a API para de aceitar requisições, termina as mensagens em andamento e fecha as conexões (até 15 s).

## Monitoramento

Com `--profile monitoring`, o Grafana traz o dashboard **Telemetry** (requisições, latência p95, 5xx, mensagens por fila, backlog, DLQ, cache). Alertas em `deploy/alerts.yml`:

| Alerta | Condição |
|---|---|
| ApiDown | `/metrics` inacessível por 1 min |
| HighErrorRate | mais de 5% de 5xx por 5 min |
| HighLatency | p95 acima de 1 s por 5 min |
| MessagesInDeadLetterQueue | qualquer mensagem na DLQ |
| FrequentRetries | mais de 0,5 retry/s por 5 min |
| QueueBacklog | mais de 1000 pendentes por 5 min |

## DLQ

Mensagens que esgotam as tentativas (ou são inválidas) vão para `TELEMETRY_DLQ`, com o payload original e os cabeçalhos `X-Error`, `X-Attempts`, `X-Failed-At` e `X-Original-Subject`. Ficam 30 dias.

```bash
nats() { docker run --rm --network v3-challenge_default natsio/nats-box nats --server nats://nats:4222 "$@"; }
nats stream ls
nats stream get TELEMETRY_DLQ 1
```

## Backup e recuperação

| Dado | Onde | Como |
|---|---|---|
| Telemetria | Postgres | `pg_dump` |
| Imagens | volume `photos` | cópia do diretório |

```bash
# backup
docker compose exec -T db pg_dump -U telemetry --clean --if-exists telemetry > backup.sql
docker run --rm -v v3-challenge_photos:/data -v "$PWD":/out alpine tar czf /out/photos.tgz -C /data .

# restauração
docker compose exec -T db psql -U telemetry -d telemetry < backup.sql
docker run --rm -v v3-challenge_photos:/data -v "$PWD":/in alpine tar xzf /in/photos.tgz -C /data
```

O banco guarda só a referência da imagem, então banco e fotos devem ser do mesmo momento.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| POST retorna 503 | NATS indisponível. A resposta traz `Retry-After` |
| POST retorna 202 e o GET não mostra o dado | Consumidor ainda não processou ou a mensagem está em retry |
| `analysis.status: pending` | `FACE_PROVIDER=none` ou análise em andamento |
| `unavailable` | Rekognition falhou (credenciais, região ou limite) |
| `no_reference` | Primeira foto do aparelho |
| `no_face` | Rekognition não encontrou rosto |
| 400 em foto | Não é JPEG/PNG, está vazia ou passa de 5 MiB |
| 413 | Corpo acima de 8 MiB |
| API não sobe | Variável inválida ou Postgres/NATS inacessível |

Para seguir uma requisição: `X-Request-ID` da resposta → `trace_id` no log → trace no Jaeger.

## Segurança

- Validação de toda entrada e limite de 8 MiB no corpo.
- O tipo da imagem é detectado pelo conteúdo, não pelo que o cliente informa.
- Chaves de armazenamento validadas contra path traversal.
- Erros internos não são expostos ao cliente.
- Credenciais apenas por variável de ambiente.
- Autenticação, rate limiting e criptografia não estão implementados (Nível 7).

## Escalabilidade e resiliência

- A API não guarda estado em memória: várias instâncias podem compartilhar Postgres, NATS e o armazenamento de fotos.
- Os consumidores competem pelas mesmas mensagens; a vazão cresce com `QUEUE_WORKERS` e com o número de instâncias.
- Banco fora do ar: as mensagens ficam em retry e, esgotadas as tentativas, vão para a DLQ.
- NATS fora do ar: a API responde 503. O reenvio é seguro por causa da idempotência.
- Cache e parada no primeiro match reduzem as chamadas ao Rekognition.
