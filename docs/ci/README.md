# Configuração preparada para GitHub Actions

`checks.yml` contém os jobs de build, `go vet` e testes com `-race` para macOS,
Ubuntu e Windows. Ele está versionado como template e ainda não está ativo.

Ao publicar a base do MVP, o GitHub recusou o push de
`.github/workflows/checks.yml` porque a credencial OAuth disponível não tem o
escopo `workflow`. O código da aplicação foi publicado com esta configuração
em `docs/ci`, preservando o conteúdo para revisão e ativação posterior.

A [issue #9](https://github.com/TrabalhoClimaLP/RepoClima/issues/9) acompanha a
ativação e a validação. Um responsável com a permissão necessária deve mover
`docs/ci/checks.yml` para `.github/workflows/checks.yml`, abrir o PR e verificar
as três plataformas. Este arquivo em `docs/ci` não executa Actions.

Os comandos já foram executados localmente no Mac a partir de um clone limpo;
isso não substitui a validação de Windows e Linux.
