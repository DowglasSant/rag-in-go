package pgvector

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"athropic/internal/rag"

	"github.com/lib/pq"
)

type Repositorio struct {
	db *sql.DB
}

func Abrir(url string) (*Repositorio, error) {
	if url == "" {
		return nil, fmt.Errorf("defina DATABASE_URL")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	return &Repositorio{db: db}, nil
}

func (r *Repositorio) Close() error {
	return r.db.Close()
}

const bloquearIndexacao = "SELECT pg_advisory_xact_lock(1380009795)"

func (r *Repositorio) prepararIndice(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	comandos := []string{
		bloquearIndexacao,
		"CREATE EXTENSION IF NOT EXISTS vector",
		`CREATE TABLE IF NOT EXISTS rag_chunks (
			documento text NOT NULL,
			posicao integer NOT NULL,
			texto text NOT NULL,
			embedding vector(1024) NOT NULL,
			PRIMARY KEY (documento, posicao)
		)`,
	}

	for _, comando := range comandos {
		if _, err := tx.ExecContext(ctx, comando); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *Repositorio) ListarTextos(ctx context.Context) (map[string][]string, error) {
	if err := r.prepararIndice(ctx); err != nil {
		return nil, err
	}

	return listarTextos(ctx, r.db)
}

func listarTextos(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[string][]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT documento, texto FROM rag_chunks ORDER BY documento, posicao")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	textos := make(map[string][]string)
	for rows.Next() {
		var documento, texto string
		if err := rows.Scan(&documento, &texto); err != nil {
			return nil, err
		}
		textos[documento] = append(textos[documento], texto)
	}

	return textos, rows.Err()
}

func (r *Repositorio) AplicarAlteracoes(ctx context.Context, anterior map[string][]string, remover []string, chunks []rag.Chunk) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, bloquearIndexacao); err != nil {
		return err
	}

	atual, err := listarTextos(ctx, tx)
	if err != nil {
		return err
	}
	if !maps.EqualFunc(anterior, atual, slices.Equal[[]string]) {
		return fmt.Errorf("outro indexador alterou o índice durante a carga, execute novamente")
	}

	if len(remover) > 0 {
		if _, err := tx.ExecContext(ctx, "DELETE FROM rag_chunks WHERE documento = ANY($1)", pq.Array(remover)); err != nil {
			return err
		}
	}

	for _, chunk := range chunks {
		vetor, err := json.Marshal(chunk.Vetor)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rag_chunks (documento, posicao, texto, embedding)
			VALUES ($1, $2, $3, $4::vector)
		`, chunk.Documento, chunk.Posicao, chunk.Texto, string(vetor)); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *Repositorio) Buscar(ctx context.Context, embedding []float32, topK int) ([]rag.Resultado, error) {
	vetor, err := json.Marshal(embedding)
	if err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT documento, posicao, texto, 1 - (embedding <=> $1::vector)
		FROM rag_chunks
		ORDER BY embedding <=> $1::vector, documento, posicao
		LIMIT $2
	`, string(vetor), topK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var resultados []rag.Resultado
	for rows.Next() {
		var resultado rag.Resultado
		if err := rows.Scan(&resultado.Documento, &resultado.Posicao, &resultado.Texto, &resultado.Similaridade); err != nil {
			return nil, err
		}
		resultados = append(resultados, resultado)
	}

	return resultados, rows.Err()
}
