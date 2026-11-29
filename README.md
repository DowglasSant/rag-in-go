# RAG didático em Go

Um exemplo de **Retrieval-Augmented Generation (RAG)** em Go para responder perguntas sobre uma loja fictícia. O indexador transforma documentos em vetores. A busca recupera os trechos mais próximos da pergunta e os usa como contexto para o Claude.

[Como funciona](#como-funciona) · [Ferramentas](#ferramentas) · [Início rápido](#início-rápido) · [Estrutura](#estrutura-do-projeto)

## Como funciona

```mermaid
flowchart LR
    subgraph I["1. Indexação"]
        D["Documentos .txt e .md"] --> C["Divisão em chunks"]
        C --> V["Voyage · embeddings dos documentos"]
    end
    V --> P[("PostgreSQL + pgvector")]
    subgraph B["2. Busca e resposta"]
        Q["Pergunta"] --> E["Voyage · embedding da pergunta"]
        E --> R["Recuperação por distância de cosseno"]
        R --> L["Claude · resposta com contexto"]
    end
    P --> R
```

**Indexação.** O indexador lê arquivos `.txt` e `.md` diretamente da pasta configurada e divide o texto em chunks de até 15 palavras. Em cada execução, compara os chunks locais com os do banco e gera embeddings para arquivos novos ou cujos trechos mudaram. Arquivos removidos ou vazios saem do índice. As alterações são aplicadas juntas em uma transação.

**Busca.** O Voyage transforma a pergunta em um vetor. O pgvector seleciona os trechos pela distância de cosseno, e o Claude recebe a pergunta junto com o texto recuperado. Por padrão, a busca usa dois chunks.

> A pasta passada ao indexador representa o conjunto completo de documentos do índice.

## Ferramentas

| Ferramenta | Papel no projeto |
| --- | --- |
| **Go 1.25.3** | Comandos de indexação e busca, clientes HTTP e logs com `log/slog` |
| **Voyage AI** · `voyage-4` | Embeddings de 1024 dimensões para documentos e perguntas |
| **PostgreSQL 16 + pgvector** | Armazenamento dos chunks e busca vetorial por distância de cosseno |
| **Anthropic Claude** · `claude-sonnet-5-5` | Geração da resposta com base nos chunks recuperados |
| **lib/pq** | Driver PostgreSQL para `database/sql` |
| **godotenv** | Leitura das variáveis do arquivo `.env` |
| **Docker** | Opção para executar o PostgreSQL com pgvector localmente |

## Início rápido

Você precisa do Go 1.25.3 ou superior, de acesso às APIs do Voyage e do Claude e de um PostgreSQL com pgvector. Se já tiver um banco compatível, use a URL dele no passo 2.

### 1. Suba o banco local

```sh
docker run -d --name rag-postgres -p 127.0.0.1:5432:5432 \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=rag pgvector/pgvector:pg16
```

### 2. Configure o ambiente

Na raiz do projeto, copie o modelo se ainda estiver sem um `.env`:

```sh
cp .env.example .env
```

| Variável | Onde é usada |
| --- | --- |
| `DATABASE_URL` | Nos dois comandos. O modelo já aponta para o banco local acima. |
| `VOYAGE_API_KEY` | Nos dois comandos, para gerar embeddings. |
| `ANTHROPIC_API_KEY` | Na busca, para gerar a resposta. |

Preencha as chaves no `.env`. Variáveis já definidas no ambiente têm prioridade sobre o arquivo, que fica fora do Git.

### 3. Indexe os documentos

Com o banco pronto, execute:

```sh
go run ./cmd/indexador
```

O comando lê `documentos/` por padrão e cria a extensão `vector` e a tabela `rag_chunks` se necessário. O usuário do banco precisa ter permissão para criar esses objetos. Use `-docs caminho/da/pasta` para indicar outra pasta.

### 4. Faça uma pergunta

```sh
go run ./cmd/busca -debug "Quando chega meu produto?"
```

Com `-debug`, você vê o arquivo, a posição, a similaridade e o texto de cada chunk recuperado. Uma saída de exemplo:

```text
atendimento.txt, chunk 2, similaridade 0.670
O prazo de entrega dos produtos varia entre 5 e 10 dias úteis.

entrega.txt, chunk 2, similaridade 0.638
A previsão de entrega aparece na finalização da compra e considera o CEP informado.

O prazo de entrega varia entre 5 e 10 dias úteis. A previsão para o seu CEP aparece na finalização da compra.
```

Use `-top 3` para recuperar três chunks ou omita `-debug` para exibir apenas a resposta em `stdout`. Os logs de execução vão para `stderr`.

## Estrutura do projeto

| Caminho | Responsabilidade |
| --- | --- |
| [`cmd/indexador`](cmd/indexador) | Configura e executa a indexação |
| [`cmd/busca`](cmd/busca) | Configura a busca e recebe a pergunta pela linha de comando |
| [`internal/indexacao`](internal/indexacao) | Leitura, chunking e atualização incremental |
| [`internal/busca`](internal/busca) | Recuperação dos trechos e geração da resposta |
| [`internal/api`](internal/api) | Clientes HTTP do Voyage e do Claude |
| [`internal/pgvector`](internal/pgvector) | Gravação transacional e consulta vetorial |
| [`internal/config`](internal/config) | Configuração do ambiente |
| [`internal/rag`](internal/rag) | Tipos compartilhados |
| [`documentos`](documentos) | Textos fictícios de e-commerce para experimentar a busca |

## Testes

```sh
go test ./...
go vet ./...
```

Os testes da indexação cobrem arquivos novos, alterados, inalterados, removidos e vazios com dependências em memória.
