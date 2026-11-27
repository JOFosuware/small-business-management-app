ifeq ($(OS),Windows_NT)
EXECUTABLE_EXT := .exe
START_BACK = powershell -NoProfile -Command "Start-Process -FilePath 'dist/shopit_api.exe' -ArgumentList '-production=false'"
START_FRONT = powershell -NoProfile -Command "Start-Process -FilePath 'dist/shopit_web.exe' -ArgumentList '-production=false'"
STOP_BACK = powershell -NoProfile -Command "$$ErrorActionPreference = 'Stop'; $$process = Get-Process -Name 'shopit_api' -ErrorAction SilentlyContinue; if ($$process) { $$process | Stop-Process }; exit 0"
STOP_FRONT = powershell -NoProfile -Command "$$ErrorActionPreference = 'Stop'; $$process = Get-Process -Name 'shopit_web' -ErrorAction SilentlyContinue; if ($$process) { $$process | Stop-Process }; exit 0"
else
EXECUTABLE_EXT :=
START_BACK = ./dist/shopit_api -production=false &
START_FRONT = ./dist/shopit_web -production=false &
STOP_BACK = pkill -SIGTERM -f "shopit_api"
STOP_FRONT = pkill -SIGTERM -f "shopit_web"
endif

dist:
	@mkdir dist

## build_back: builds the back end
build_back: dist
	@echo "Building back end..."
	@go build -o dist/shopit_api$(EXECUTABLE_EXT) ./cmd/api
	@echo "Back end built!"

## start: back end
start: start_back start_front

## start_back: starts the back end
start_back: build_back
	@echo "Starting the back end..."
	@$(START_BACK)
	@echo "Back end running!"

## build_front: builds the front end
build_front: dist
	@echo "Building front end..."
	@go build -o dist/shopit_web$(EXECUTABLE_EXT) ./cmd/web
	@echo "Front end built!"

## start_front: starts the front end
start_front: build_front
	@echo "Starting the front end..."
	@$(START_FRONT)
	@echo "Front end running!"

## stop: stops the back end and front end
stop: stop_back stop_front
	@echo "All applications stopped"

## stop_back: stops the back end
stop_back:
	@echo "Stopping the back end..."
	@-$(STOP_BACK)
	@echo "Stopped back end"

## stop_front: stops the front end
stop_front:
	@echo "Stopping the front end..."
	@-$(STOP_FRONT)
	@echo "Stopped front end"
