using DuckDB.NET.Data;
using ParseService.Model;
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;

namespace App.Pipelines.Consumers
{
    /// <summary>
    /// Consumes PlayerAction batches and writes them to a DuckDB database file.
    /// The database can be queried concurrently using DuckDB CLI in read-only mode:
    /// duckdb -readonly "path/to/database.duckdb"
    /// </summary>
    public class DuckDbFileConsumer : IPlayerActionConsumer, IDisposable
    {
        private readonly string _outputFilePath;
        private readonly DuckDBConnection _connection;
        private readonly object _lock = new();
        private bool _disposed;
        private int _totalCount;

        public event Action<int>? OnBatchConsumed;

        /// <summary>
        /// Gets the full path to the output DuckDB database file.
        /// </summary>
        public string OutputFilePath => _outputFilePath;

        /// <summary>
        /// Creates a new DuckDbFileConsumer.
        /// </summary>
        /// <param name="outputFolder">The folder where the DuckDB file will be written.</param>
        /// <param name="fileName">Optional filename (without extension). If null, a timestamp-based name is used.</param>
        public DuckDbFileConsumer(string outputFolder, string? fileName = null)
        {
            Directory.CreateDirectory(outputFolder);
            
            var actualFileName = string.IsNullOrWhiteSpace(fileName)
                ? $"eq_parsed_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}"
                : SanitizeFileName(fileName);
            
            _outputFilePath = Path.Combine(outputFolder, $"{actualFileName}.duckdb");

            // Create connection to the database file
            _connection = new DuckDBConnection($"Data Source={_outputFilePath}");
            _connection.Open();

            // Create the table if it doesn't exist
            CreateTable();
        }

        private static string SanitizeFileName(string fileName)
        {
            var invalidChars = Path.GetInvalidFileNameChars();
            var sanitized = new string(fileName.Where(c => !invalidChars.Contains(c)).ToArray());
            
            if (sanitized.EndsWith(".duckdb", StringComparison.OrdinalIgnoreCase))
            {
                sanitized = sanitized[..^7];
            }
            
            return string.IsNullOrWhiteSpace(sanitized) 
                ? $"eq_parsed_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}" 
                : sanitized;
        }

        private void CreateTable()
        {
            using var command = _connection.CreateCommand();
            command.CommandText = @"
                CREATE TABLE IF NOT EXISTS player_actions (
                    ActionSequence INTEGER,
                    ParseMatchType VARCHAR,
                    ActingActor VARCHAR,
                    Action VARCHAR,
                    TargetActor VARCHAR,
                    Amount INTEGER,
                    Extra VARCHAR,
                    EventOccuredAt TIMESTAMP,
                    Skill VARCHAR,
                    UnrealizedAmount INTEGER,
                    Type VARCHAR,
                    What VARCHAR,
                    CombatId VARCHAR,
                    ActionId VARCHAR,
                    ActingActorIsPlayer BOOLEAN,
                    TargetActorIsPlayer BOOLEAN,
                    ParsedLine VARCHAR
                )";
            command.ExecuteNonQuery();
        }

        public void ConsumeBatch(IEnumerable<PlayerAction> actions)
        {
            var actionList = actions.Where(a => a != null).ToList();
            
            if (actionList.Count == 0)
                return;

            lock (_lock)
            {
                WriteBatch(actionList);
                _totalCount += actionList.Count;
            }

            OnBatchConsumed?.Invoke(actionList.Count);
        }

        private void WriteBatch(List<PlayerAction> actions)
        {
            using var transaction = _connection.BeginTransaction();
            
            try
            {
                using var command = _connection.CreateCommand();
                command.Transaction = transaction;
                
                // Use parameterized insert for safety and performance
                command.CommandText = @"
                    INSERT INTO player_actions (
                        ActionSequence, ParseMatchType, ActingActor, Action, TargetActor,
                        Amount, Extra, EventOccuredAt, Skill, UnrealizedAmount,
                        Type, What, CombatId, ActionId, ActingActorIsPlayer, 
                        TargetActorIsPlayer, ParsedLine
                    ) VALUES (
                        $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
                    )";

                var p1 = command.CreateParameter(); p1.ParameterName = "$1"; command.Parameters.Add(p1);
                var p2 = command.CreateParameter(); p2.ParameterName = "$2"; command.Parameters.Add(p2);
                var p3 = command.CreateParameter(); p3.ParameterName = "$3"; command.Parameters.Add(p3);
                var p4 = command.CreateParameter(); p4.ParameterName = "$4"; command.Parameters.Add(p4);
                var p5 = command.CreateParameter(); p5.ParameterName = "$5"; command.Parameters.Add(p5);
                var p6 = command.CreateParameter(); p6.ParameterName = "$6"; command.Parameters.Add(p6);
                var p7 = command.CreateParameter(); p7.ParameterName = "$7"; command.Parameters.Add(p7);
                var p8 = command.CreateParameter(); p8.ParameterName = "$8"; command.Parameters.Add(p8);
                var p9 = command.CreateParameter(); p9.ParameterName = "$9"; command.Parameters.Add(p9);
                var p10 = command.CreateParameter(); p10.ParameterName = "$10"; command.Parameters.Add(p10);
                var p11 = command.CreateParameter(); p11.ParameterName = "$11"; command.Parameters.Add(p11);
                var p12 = command.CreateParameter(); p12.ParameterName = "$12"; command.Parameters.Add(p12);
                var p13 = command.CreateParameter(); p13.ParameterName = "$13"; command.Parameters.Add(p13);
                var p14 = command.CreateParameter(); p14.ParameterName = "$14"; command.Parameters.Add(p14);
                var p15 = command.CreateParameter(); p15.ParameterName = "$15"; command.Parameters.Add(p15);
                var p16 = command.CreateParameter(); p16.ParameterName = "$16"; command.Parameters.Add(p16);
                var p17 = command.CreateParameter(); p17.ParameterName = "$17"; command.Parameters.Add(p17);

                foreach (var action in actions)
                {
                    p1.Value = action.ActionSequence;
                    p2.Value = action.ParseMatchType.ToString();
                    p3.Value = action.ActingActor ?? (object)DBNull.Value;
                    p4.Value = action.Action ?? (object)DBNull.Value;
                    p5.Value = action.TargetActor ?? (object)DBNull.Value;
                    p6.Value = action.Amount ?? (object)DBNull.Value;
                    p7.Value = action.Extra ?? (object)DBNull.Value;
                    p8.Value = action.EventOccuredAt;
                    p9.Value = action.Skill ?? (object)DBNull.Value;
                    p10.Value = action.UnrealizedAmount ?? (object)DBNull.Value;
                    p11.Value = action.Type ?? (object)DBNull.Value;
                    p12.Value = action.What ?? (object)DBNull.Value;
                    p13.Value = action.CombatId.ToString();
                    p14.Value = action.ActionId.ToString();
                    p15.Value = action.ActingActorIsPlayer;
                    p16.Value = action.TargetActorIsPlayer;
                    p17.Value = action.ParsedLine ?? (object)DBNull.Value;

                    command.ExecuteNonQuery();
                }

                transaction.Commit();
            }
            catch
            {
                transaction.Rollback();
                throw;
            }
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;

            _connection?.Close();
            _connection?.Dispose();
        }
    }
}
