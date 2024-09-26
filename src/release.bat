@echo off

RMDIR release\app /S /Q 
dotnet build -o release\app --configuration Release