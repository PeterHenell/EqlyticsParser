using DuckDB.NET.Data;
using System;
using System.Collections.Generic;
using System.Linq;

namespace Frontend.Analytics
{
    /// <summary>
    /// Validates that a Parquet file has a schema compatible with PlayerAction.
    /// </summary>
    public static class ParquetSchemaValidator
    {
        // Expected columns from PlayerAction
        private static readonly HashSet<string> RequiredColumns = new(StringComparer.OrdinalIgnoreCase)
        {
            "ActionSequence",
            "ParseMatchType",
            "ActingActor",
            "Action",
            "TargetActor",
            "Amount",
            "Extra",
            "EventOccuredAt",
            "Skill",
            "UnrealizedAmount",
            "Type",
            "What",
            "CombatId",
            "ActionId",
            "ActingActorIsPlayer",
            "TargetActorIsPlayer"
        };

        /// <summary>
        /// Validates that the Parquet file at the given path has the expected PlayerAction schema.
        /// </summary>
        /// <param name="filePath">Path to the Parquet file.</param>
        /// <returns>Validation result with success status and any error message.</returns>
        public static (bool IsValid, string? ErrorMessage, IReadOnlyList<string>? Columns) ValidateSchema(string filePath)
        {
            AppLogger.LogInfo($"Validating schema for file: {filePath}");
            
            try
            {
                AppLogger.LogDebug("Creating DuckDB connection...");
                using var connection = new DuckDBConnection("Data Source=:memory:");
                
                AppLogger.LogDebug("Opening connection...");
                connection.Open();

                // Query the schema of the Parquet file
                using var command = connection.CreateCommand();
                var escapedPath = EscapePath(filePath);
                command.CommandText = $"DESCRIBE SELECT * FROM read_parquet('{escapedPath}')";

                AppLogger.LogDebug($"Executing: {command.CommandText}");
                
                var columns = new List<string>();
                using var reader = command.ExecuteReader();
                
                while (reader.Read())
                {
                    var columnName = reader.GetString(0);
                    columns.Add(columnName);
                }

                AppLogger.LogInfo($"Found {columns.Count} columns: {string.Join(", ", columns)}");

                // Check for missing required columns
                var missingColumns = RequiredColumns
                    .Where(rc => !columns.Any(c => c.Equals(rc, StringComparison.OrdinalIgnoreCase)))
                    .ToList();

                if (missingColumns.Count > 0)
                {
                    var errorMsg = $"Missing required columns: {string.Join(", ", missingColumns)}";
                    AppLogger.LogWarning(errorMsg);
                    return (false, errorMsg, columns);
                }

                AppLogger.LogInfo("Schema validation successful");
                return (true, null, columns);
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "ValidateSchema");
                return (false, $"Failed to read Parquet file: {ex.Message}", null);
            }
        }

        /// <summary>
        /// Gets basic statistics about the Parquet file.
        /// </summary>
        public static (long RowCount, string? ErrorMessage) GetRowCount(string filePath)
        {
            AppLogger.LogDebug($"Getting row count for: {filePath}");
            
            try
            {
                using var connection = new DuckDBConnection("Data Source=:memory:");
                connection.Open();

                using var command = connection.CreateCommand();
                var escapedPath = EscapePath(filePath);
                command.CommandText = $"SELECT COUNT(*) FROM read_parquet('{escapedPath}')";
                
                AppLogger.LogDebug($"Executing: {command.CommandText}");
                
                var result = command.ExecuteScalar();
                var rowCount = Convert.ToInt64(result);
                
                AppLogger.LogInfo($"Row count: {rowCount}");
                return (rowCount, null);
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "GetRowCount");
                return (0, ex.Message);
            }
        }

        private static string EscapePath(string path)
        {
            return path.Replace("'", "''").Replace("\\", "/");
        }
    }
}
