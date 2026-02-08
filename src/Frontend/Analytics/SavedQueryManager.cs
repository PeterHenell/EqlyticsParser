using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;

namespace Frontend.Analytics
{
    /// <summary>
    /// Manages saving and loading of SQL queries.
    /// </summary>
    public class SavedQueryManager
    {
        private static readonly string QueriesFilePath;
        private static readonly object _lock = new();
        
        static SavedQueryManager()
        {
            var appDataFolder = Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                "EQLogParser");
            Directory.CreateDirectory(appDataFolder);
            QueriesFilePath = Path.Combine(appDataFolder, "saved_queries.json");
        }

        /// <summary>
        /// Gets all saved queries.
        /// </summary>
        public static Dictionary<string, string> GetAllQueries()
        {
            lock (_lock)
            {
                try
                {
                    if (!File.Exists(QueriesFilePath))
                    {
                        return new Dictionary<string, string>();
                    }

                    var json = File.ReadAllText(QueriesFilePath);
                    return JsonSerializer.Deserialize<Dictionary<string, string>>(json) 
                           ?? new Dictionary<string, string>();
                }
                catch (Exception ex)
                {
                    AppLogger.LogException(ex, "GetAllQueries");
                    return new Dictionary<string, string>();
                }
            }
        }

        /// <summary>
        /// Checks if a query with the given name exists.
        /// </summary>
        public static bool QueryExists(string name)
        {
            var queries = GetAllQueries();
            return queries.ContainsKey(name);
        }

        /// <summary>
        /// Saves a query with the given name.
        /// </summary>
        public static void SaveQuery(string name, string query)
        {
            lock (_lock)
            {
                try
                {
                    var queries = GetAllQueries();
                    queries[name] = query;

                    var json = JsonSerializer.Serialize(queries, new JsonSerializerOptions 
                    { 
                        WriteIndented = true 
                    });
                    File.WriteAllText(QueriesFilePath, json);
                    
                    AppLogger.LogInfo($"Query saved: {name}");
                }
                catch (Exception ex)
                {
                    AppLogger.LogException(ex, "SaveQuery");
                    throw;
                }
            }
        }

        /// <summary>
        /// Gets a query by name.
        /// </summary>
        public static string? GetQuery(string name)
        {
            var queries = GetAllQueries();
            return queries.TryGetValue(name, out var query) ? query : null;
        }

        /// <summary>
        /// Deletes a query by name.
        /// </summary>
        public static bool DeleteQuery(string name)
        {
            lock (_lock)
            {
                try
                {
                    var queries = GetAllQueries();
                    if (queries.Remove(name))
                    {
                        var json = JsonSerializer.Serialize(queries, new JsonSerializerOptions 
                        { 
                            WriteIndented = true 
                        });
                        File.WriteAllText(QueriesFilePath, json);
                        
                        AppLogger.LogInfo($"Query deleted: {name}");
                        return true;
                    }
                    return false;
                }
                catch (Exception ex)
                {
                    AppLogger.LogException(ex, "DeleteQuery");
                    return false;
                }
            }
        }
    }
}
