FUNCTION-NAME=my-first-function
REGION=europe-west1
BUCKET=eqlograw

# enable apis https://console.cloud.google.com/apis/enableflow?apiid=cloudbuild.googleapis.com,artifactregistry.googleapis.com,eventarc.googleapis.com,run.googleapis.com,logging.googleapis.com,pubsub.googleapis.com,cloudfunctions.googleapis.com,storage.googleapis.com&redirect=https:%2F%2Fcloud.google.com%2Ffunctions%2Fdocs%2Ftutorials%2Fstorage&_ga=2.172043942.464362550.1662382425-1572553033.1660199953&authuser=1&project=eqlogalytics

# HELP
# This will output the help for each task
# thanks to https://marmelab.com/blog/2016/02/29/auto-documented-makefile.html
.PHONY: help 

help: ## This help.
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.DEFAULT_GOAL := help

init: 
	gcloud config set project eqlogalytics
	{ \
	set -e ;\
	PROJECT_ID=$$(gcloud config get-value project) ;\
	PROJECT_NUMBER=$$(gcloud projects list --filter="project_id:$$PROJECT_ID" --format='value(project_number)') ;\
 \
	SERVICE_ACCOUNT=$$(gsutil kms serviceaccount -p $$PROJECT_NUMBER) ;\
 \
	gcloud projects add-iam-policy-binding $$PROJECT_ID \
		--member serviceAccount:$$SERVICE_ACCOUNT \
		--role roles/pubsub.publisher ;\
	}
deploy:
	gcloud functions deploy $(FUNCTION-NAME) \
		--gen2 \
		--runtime=dotnet3 \
		--region=$(REGION) \
		--source=. \
		--entry-point=HelloGcs.Function \
		--trigger-event-filters="type=google.cloud.storage.object.v1.finalized" \
		--trigger-event-filters="bucket=$(BUCKET)" \
		--quiet



cp:
	gsutil cp Function.cs gs://$(BUCKET)/Function.cs

test: cp logs

describe:
	gcloud functions describe $(FUNCTION-NAME)

clean:
	gcloud functions delete $(FUNCTION-NAME) --gen2 --region $(REGION) --quiet

logs:
	gcloud beta functions logs read $(FUNCTION-NAME) --gen2 --limit=100 --region=$(REGION)