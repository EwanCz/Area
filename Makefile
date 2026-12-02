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
	@echo 'not implemented'

mobile:
	@echo 'not implemented'

tests:
	cd back && go test ./...

clean:
	rm -rf back/bin

fclean: clean
	@echo 'cleaned repo'

re: fclean all

.PHONY: all server web mobile tests clean fclean re
