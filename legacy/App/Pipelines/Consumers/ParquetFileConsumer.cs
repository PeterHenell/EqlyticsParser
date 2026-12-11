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
    /// Consumes PlayerAction batches and writes them to a single Parquet file.
    /// The file is optimized for analytics queries with DuckDB.
    /// </summary>
    public class ParquetFileConsumer : IPlayerActionConsumer, IDisposable
    {
        private readonly string _outputFilePath;
        private readonly object _lock = new();
        private readonly List<PlayerAction> _allActions = new();
        private bool _disposed;
        private int _totalCount;

        public event Action<int>? OnBatchConsumed;

        /// <summary>
        /// Gets the full path to the output Parquet file.
        /// </summary>
        public string OutputFilePath => _outputFilePath;

        /// <summary>
        /// Creates a new ParquetFileConsumer.
        /// </summary>
        /// <param name="outputFolder">The folder where the Parquet file will be written.</param>
        /// <param name="fileName">Optional filename (without extension). If null, a timestamp-based name is used.</param>
        public ParquetFileConsumer(string outputFolder, string? fileName = null)
        {
            Directory.CreateDirectory(outputFolder);
            
            var actualFileName = string.IsNullOrWhiteSpace(fileName)
                ? $"eq_parsed_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}"
                : SanitizeFileName(fileName);
            
            _outputFilePath = Path.Combine(outputFolder, $"{actualFileName}.parquet");
        }

        private static string SanitizeFileName(string fileName)
        {
            // Remove invalid characters from filename
            var invalidChars = Path.GetInvalidFileNameChars();
            var sanitized = new string(fileName.Where(c => !invalidChars.Contains(c)).ToArray());
            
            // Remove .parquet extension if user included it
            if (sanitized.EndsWith(".parquet", StringComparison.OrdinalIgnoreCase))
            {
                sanitized = sanitized[..^8];
            }
            
            return string.IsNullOrWhiteSpace(sanitized) 
                ? $"eq_parsed_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}" 
                : sanitized;
        }

        public void ConsumeBatch(IEnumerable<PlayerAction> actions)
        {
            var actionList = actions.Where(a => a != null).ToList();
            
            lock (_lock)
            {
                _allActions.AddRange(actionList);
                _totalCount += actionList.Count;
            }

            OnBatchConsumed?.Invoke(actionList.Count);
        }

        /// <summary>
        /// Writes all accumulated actions to the Parquet file.
        /// This should be called after all batches have been consumed.
        /// </summary>
        public void Flush()
        {
            List<PlayerAction> actionsToWrite;
            
            lock (_lock)
            {
                if (_allActions.Count == 0)
                    return;
                
                actionsToWrite = _allActions.ToList();
            }

            WriteToParquet(actionsToWrite);
        }

        private void WriteToParquet(List<PlayerAction> actions)
        {
            // Define the schema matching PlayerAction properties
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
                new DataField<bool>("TargetActorIsPlayer")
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

            using var fileStream = File.Create(_outputFilePath);
            using var parquetWriter = ParquetWriter.CreateAsync(schema, fileStream).Result;
            
            // Use Snappy compression for good balance of speed and size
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
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;

            // Write any remaining data
            Flush();
        }
    }
}
