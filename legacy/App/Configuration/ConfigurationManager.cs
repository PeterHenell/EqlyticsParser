using Newtonsoft.Json;
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Text;
using System.Threading.Tasks;

namespace App.Configuration
{
    public class ConfigurationManager
    {
        public Config Config { get; set; }
        private readonly string configFilePath;

        private ConfigurationManager(Config conf, string configFilepath)
        {
            this.Config = conf;
            this.configFilePath = configFilepath;

        }
        public static ConfigurationManager FromFilePath(string filePath)
        {
            var config = LoadSavedState(filePath);
            return new ConfigurationManager(config, filePath);
        }

        private static Config LoadSavedState(string loadPath)
        {
            if (File.Exists(loadPath))
            {
                string json = File.ReadAllText(loadPath);
                Config state = JsonConvert.DeserializeObject<Config>(json);
                return state;
            }
            
            return new Config { batch_size = 1000, logfile_path = "", seconds_between_combats = 15, output_folder = "output" };
        }
        public void SaveState()
        {
            string json = JsonConvert.SerializeObject(Config, Formatting.Indented);
            File.WriteAllText(configFilePath, json);
        }
    }
    public class Config
    {
        public string logfile_path { get; set; }
        public int batch_size { get; set; }
        public int seconds_between_combats { get; set; }

        public string output_folder { get; set; }
    }
}
