
JOB_NAME=parselogjob
REGION=europe-west1
IMAGE-HOST=${REGION}-docker.pkg.dev
PROJECT=eqlogalytics
REPO=eqlogparser
IMAGE-NAME=eqlogparser
TAG=1.0
IMAGE-URL=${IMAGE-HOST}/${PROJECT}/${REPO}/${IMAGE-NAME}:${TAG}
JOB-SERVICE_ACCOUNT=sa-run-dbt@eqlogalytics.iam.gserviceaccount.com

test: build
	docker run -it --rm ${IMAGE-URL}

build:
	docker build -t ${IMAGE-URL} .

push:
	docker push ${IMAGE-URL}

create-job:
	gcloud beta run jobs create ${JOB_NAME} --image ${IMAGE-URL} --service-account=${sa-run-dbt}

update-job: remove-job create-job

run-job:
	gcloud beta run jobs execute ${JOB_NAME}

remove-job:
	gcloud beta run jobs delete ${JOB_NAME}


list:
	gcloud artifacts docker images list ${IMAGE-HOST}/${PROJECT}/${REPO}

init:
	VERSION=2.1.5
	OS=linux
	ARCH=amd64
	curl -fsSL "https://github.com/GoogleCloudPlatform/docker-credential-gcr/releases/download/v${VERSION}/docker-credential-gcr_${OS}_${ARCH}-${VERSION}.tar.gz" | tar xz docker-credential-gcr && chmod +x docker-credential-gcr && sudo mv docker-credential-gcr /usr/bin/

	# requires docker credentials helper
	docker-credential-gcr configure-docker --registries=${IMAGE-HOST}
	gcloud config set run/region ${REGION}
