package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"athropic/internal/api"
	"athropic/internal/config"
	"athropic/internal/indexacao"
	"athropic/internal/pgvector"
)

func main() {
	diretorio := flag.String("docs", "documentos", "diretório dos arquivos .txt e .md")
	flag.Parse()

	if err := executar(context.Background(), *diretorio); err != nil {
		log.Fatal(err)
	}
}

func executar(ctx context.Context, diretorio string) error {
	if err := config.CarregarEnv(); err != nil {
		return err
	}

	chaveVoyage := os.Getenv("VOYAGE_API_KEY")
	if chaveVoyage == "" {
		return fmt.Errorf("defina VOYAGE_API_KEY")
	}

	repositorio, err := pgvector.Abrir(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer repositorio.Close()

	httpClient := &http.Client{Timeout: 60 * time.Second}
	indexador := indexacao.Novo(api.NovoVoyage(httpClient, chaveVoyage), repositorio)
	total, err := indexador.Indexar(ctx, diretorio)
	if err != nil {
		return err
	}

	fmt.Printf("%d chunks indexados.\n", total)
	return nil
}
