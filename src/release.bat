@echo off

RMDIR active\release /S /Q 
dotnet build -o active\release --configuration Release
copy "Rampage World Tour_aradune-20230331-181949.txt" active\release\

#C:\Games\EverQuest\Logs\eqlog_Anamorf_teek.txt