# syntax=docker/dockerfile:1
FROM mcr.microsoft.com/dotnet/sdk:6.0 AS build-env
WORKDIR /app

# Copy csproj and restore as distinct layers
COPY ./src/App/App.csproj  ./App/App.csproj 
COPY ./src/ParseService/ParseService.csproj  ./ParseService/ParseService.csproj 
RUN dotnet restore ./App/App.csproj 
#RUN dotnet restore ./src/ParseService/ParseService.csproj

# Copy everything else and build
COPY ./src .
RUN dotnet publish ./App.sln -c Release -o out
# about ready to run compilation https://www.docker.com/blog/9-tips-for-containerizing-your-net-application/
#RUN dotnet build -o /app -r linux-x64 /p:PublishReadyToRun=true
#RUN dotnet publish -o /publish -r linux-x64 --self-contained true --no-restore /p:PublishTrimmed=true /p:PublishReadyToRun=true /p:PublishSingleFile=true
 
# Build runtime image
FROM mcr.microsoft.com/dotnet/runtime:3.1-alpine
RUN apk add --update \
    python3 \
    py-pip \
    py-cffi \
    py-cryptography \
  && pip install --upgrade pip \
  && pip install gsutil \
  && rm -rf /var/cache/apk/*

ENV DOTNET_EnableDiagnostics=0

WORKDIR /app
COPY --from=build-env /app/out .
RUN mkdir Logs

COPY ./script.sh /script.sh
RUN chmod +x /script.sh

ENTRYPOINT [ "/script.sh" ]
