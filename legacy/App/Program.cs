using App.Configuration;
using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using ParseService.Services.RaidServices;
using Sharprompt;
using Sharprompt.Fluent;
using System;
using System.IO;
using System.Threading;

namespace App
{
    public class Program
    {
        static void Main(string[] args)
        {
            var manager =  ConfigurationManager.FromFilePath("settings.json");

            string logFilePath = Prompt.Input<string>(o => o.WithMessage("Enter path to eq log file")
                                                            .WithDefaultValue(manager.Config.logfile_path));
            manager.Config.logfile_path = logFilePath;
            manager.SaveState();

            var logfolder = Path.GetDirectoryName(logFilePath);
            var logfileName = Path.GetFileName(logFilePath);
            string[] components = logfileName.Replace(".txt", "").Split("_");

            if (components.Length != 3)
            {
                throw new System.ArgumentException("Log file name must be standard pattern of eqlog_CharacterName_server.txt", logfileName);
            }

            string server = components[2];
            string playername = components[1];

            // Setup cancellation with Ctrl+C
            using var cts = new CancellationTokenSource();
            Console.CancelKeyPress += (s, e) =>
            {
                e.Cancel = true;
                Console.WriteLine("Stopping parser...");
                cts.Cancel();
            };

            var roosterService = RoosterService.CreateEmpty();
            var source = new EqLogStreamSource(logfolder, logfileName);
            var consumer = new SingleFilePerBatchConsumer(manager.Config.output_folder);
            
            Console.WriteLine("Parser started. Press Ctrl+C to stop.");
            Pipelines.PlayerActionPipeline.RunAsPlayerConsumer(playername, source, consumer, manager.Config.batch_size, roosterService, cts.Token);
            Console.WriteLine("Parser stopped.");
        } 
    }
}



