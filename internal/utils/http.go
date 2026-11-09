package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const UserAgent = "RepoClima/0.1 (+https://github.com/TrabalhoClimaLP/RepoClima)"

func GetJSON(ctx context.Context, client *http.Client, address string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json")
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("falha ao consultar serviço: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("serviço respondeu HTTP %d", response.StatusCode)
	}
	const maxBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return fmt.Errorf("ler resposta: %w", err)
	}
	if len(data) > maxBytes {
		return fmt.Errorf("resposta do serviço excedeu o limite de tamanho")
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("resposta JSON inválida: %w", err)
	}
	return nil
}
