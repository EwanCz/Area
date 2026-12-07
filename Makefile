##
## EPITECH PROJECT, 2026
## makefile
## File description:
## makefile
##

all: server

server:
	cd back && go build -o bin/ ./cmd/...

web:
	cd front/web && npm run build

mobile:
	@echo 'not implemented'

tests:
	cd back && go test ./...
	cd front/web && npm test

clean:
	rm -rf back/bin front/web/dist

fclean: clean
	@echo 'cleaned repo'

re: fclean all

.PHONY: all server web mobile tests clean fclean re
