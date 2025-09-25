# Labs Go 02

Este projeto contém dois microserviços em Go (`service-a` e `service-b`) que se comunicam entre si e enviam traces para o Zipkin através do OpenTelemetry Collector.

## Configuração

Antes de executar o projeto, você precisa configurar sua chave da API do WeatherAPI.

1.  Crie uma cópia do arquivo `.env.example` e renomeie para `.env`:

    ```bash
    cp .env.example .env
    ```

2.  Abra o arquivo `.env` e adicione sua chave da API:

    ```
    WEATHER_API_KEY=sua_chave_de_api_aqui
    ```

## Como executar

Com a configuração concluída, para subir os serviços, certifique-se de ter o Docker e o Docker Compose instalados e execute o seguinte comando na raiz do projeto:

```bash
docker-compose up -d
```

Isso irá construir as imagens dos serviços e iniciar todos os contêineres em background.

## Testando o serviço

Após os contêineres estarem em execução, você pode testar o endpoint do `service-a` com o seguinte comando `curl`:

```bash
curl --location 'localhost:8080/cep' \
--header 'Content-Type: application/json' \
--data '{
    "cep": "36033220"
}'
```

A resposta deve ser um JSON contendo a cidade e as temperaturas em Celsius, Fahrenheit e Kelvin.

## Visualizando os traces

Para visualizar os traces gerados pela aplicação, acesse o Zipkin no seu navegador:

[http://localhost:9411](http://localhost:9411)
# labs-go-2
