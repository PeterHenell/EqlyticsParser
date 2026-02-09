using Parquet;
using Parquet.Data;
using Parquet.Schema;
using ParseService.Model;
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;

namespace App.Pipelines.Consumers
{
    /// <summary>
    /// Consumes PlayerAction batches and writes each batch to a separate Parquet file.
    /// This enables concurrent querying with DuckDB while the app is still writing.
    /// 
    /// Usage from DuckDB CLI (while monitoring):
    ///   SELECT * FROM read_parquet('C:/path/to/output/*.parquet');
    /// 
    /// The glob pattern will pick up new files as they are written.
    /// </summary>
    public class StreamingParquetConsumer : IPlayerActionConsumer, IDisposable
    {
        private readonly string _outputFolder;
        private readonly string _baseFileName;
        private readonly object _lock = new();
        private bool _disposed;
        private int _fileIndex = 0;
        private int _totalCount = 0;

        public event Action<int>? OnBatchConsumed;

        /// <summary>
        /// Gets the output folder path where Parquet files are written.
        /// </summary>
        public string OutputFilePath => _outputFolder;

        /// <summary>
        /// Gets the glob pattern for querying all output files with DuckDB.
        /// </summary>
        public string GlobPattern => Path.Combine(_outputFolder, $"{_baseFileName}_*.parquet").Replace("\\", "/");

        /// <summary>
        /// Gets the base filename used for output files.
        /// </summary>
        public string BaseFileName => _baseFileName;

        /// <summary>
        /// Creates a new StreamingParquetConsumer.
        /// </summary>
        /// <param name="outputFolder">The folder where the Parquet files will be written.</param>
        /// <param name="baseFileName">Optional base filename. If null, a timestamp-based name is used.</param>
        public StreamingParquetConsumer(string outputFolder, string? baseFileName = null)
        {
            Directory.CreateDirectory(outputFolder);
            
            _baseFileName = string.IsNullOrWhiteSpace(baseFileName)
                ? $"eq_stream_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}"
                : SanitizeFileName(baseFileName);
            
            _outputFolder = outputFolder;
        }

        private static string SanitizeFileName(string fileName)
        {
            var invalidChars = Path.GetInvalidFileNameChars();
            var sanitized = new string(fileName.Where(c => !invalidChars.Contains(c)).ToArray());
            
            // Remove common extensions if user included them
            foreach (var ext in new[] { ".parquet", ".duckdb", ".db" })
            {
                if (sanitized.EndsWith(ext, StringComparison.OrdinalIgnoreCase))
                {
                    sanitized = sanitized[..^ext.Length];
                }
            }
            
            return string.IsNullOrWhiteSpace(sanitized) 
                ? $"eq_stream_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}" 
                : sanitized;
        }

        public void ConsumeBatch(IEnumerable<PlayerAction> actions)
        {
            var actionList = actions.Where(a => a != null).ToList();
            
            if (actionList.Count == 0)
                return;

            lock (_lock)
            {
                WriteBatchToParquet(actionList);
                _totalCount += actionList.Count;
                _fileIndex++;
            }

            OnBatchConsumed?.Invoke(actionList.Count);
        }

        private void WriteBatchToParquet(List<PlayerAction> actions)
        {
            // Create a new parquet file for this batch
            var filePath = Path.Combine(_outputFolder, $"{_baseFileName}_{_fileIndex:D6}.parquet");

            // Define the schema
            var schema = new ParquetSchema(
                new DataField<int>("ActionSequence"),
                new DataField<string>("ParseMatchType"),
                new DataField<string>("ActingActor"),
                new DataField<string>("Action"),
                new DataField<string>("TargetActor"),
                new DataField<int?>("Amount"),
                new DataField<string>("Extra"),
                new DataField<DateTime>("EventOccuredAt"),
                new DataField<string>("Skill"),
                new DataField<int?>("UnrealizedAmount"),
                new DataField<string>("Type"),
                new DataField<string>("What"),
                new DataField<string>("CombatId"),
                new DataField<string>("ActionId"),
                new DataField<bool>("ActingActorIsPlayer"),
                new DataField<bool>("TargetActorIsPlayer"),
                new DataField<string>("ParsedLine")
            );

            // Extract columns from actions
            var actionSequence = actions.Select(a => a.ActionSequence).ToArray();
            var parseMatchType = actions.Select(a => a.ParseMatchType.ToString()).ToArray();
            var actingActor = actions.Select(a => a.ActingActor ?? "").ToArray();
            var action = actions.Select(a => a.Action ?? "").ToArray();
            var targetActor = actions.Select(a => a.TargetActor ?? "").ToArray();
            var amount = actions.Select(a => a.Amount).ToArray();
            var extra = actions.Select(a => a.Extra ?? "").ToArray();
            var eventOccuredAt = actions.Select(a => a.EventOccuredAt).ToArray();
            var skill = actions.Select(a => a.Skill ?? "").ToArray();
            var unrealizedAmount = actions.Select(a => a.UnrealizedAmount).ToArray();
            var type = actions.Select(a => a.Type ?? "").ToArray();
            var what = actions.Select(a => a.What ?? "").ToArray();
            var combatId = actions.Select(a => a.CombatId.ToString()).ToArray();
            var actionId = actions.Select(a => a.ActionId.ToString()).ToArray();
            var actingActorIsPlayer = actions.Select(a => a.ActingActorIsPlayer).ToArray();
            var targetActorIsPlayer = actions.Select(a => a.TargetActorIsPlayer).ToArray();
            var parsedLine = actions.Select(a => a.ParsedLine ?? "").ToArray();

            using var fileStream = File.Create(filePath);
            using var parquetWriter = ParquetWriter.CreateAsync(schema, fileStream).Result;
            
            parquetWriter.CompressionMethod = CompressionMethod.Snappy;

            using var rowGroupWriter = parquetWriter.CreateRowGroup();
            
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[0], actionSequence)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[1], parseMatchType)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[2], actingActor)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[3], action)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[4], targetActor)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[5], amount)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[6], extra)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[7], eventOccuredAt)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[8], skill)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[9], unrealizedAmount)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[10], type)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[11], what)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[12], combatId)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[13], actionId)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[14], actingActorIsPlayer)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[15], targetActorIsPlayer)).Wait();
            rowGroupWriter.WriteColumnAsync(new DataColumn(schema.DataFields[16], parsedLine)).Wait();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            // Nothing to dispose - each parquet file is written and closed immediately
        }
    }
}
