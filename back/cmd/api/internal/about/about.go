package about

import (
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/connectors"
)

func GetVersion() string {
	return "1.0"
}

func GenerateServices() ([]api.AboutService, error) {
	var json []api.AboutService

	registry, err := connectors.Registry()

	if err != nil {
		return json, err
	}

	return json, nil
}
