#!/bin/sh
gsutil cat gs://eqlograw/eqlog_Anamorf_aradune.txt | dotnet App.dll stdin -p Anamorf -s aradune -r . -o . -t json -c 10 -b 10000 -m ObjectStorageConsumer

