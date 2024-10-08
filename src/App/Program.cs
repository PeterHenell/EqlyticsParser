using App.Configuration;
using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using ParseService.Services.RaidServices;
using Sharprompt;
using Sharprompt.Fluent;
using System;
using System.IO;
using System.Linq;

namespace App
{
    public class Program
    {
        static void Main(string[] args)
        {
            var manager =  ConfigurationManager.FromFilePath("settings.json");

            string eqlogfolder = Prompt.Input<string>(o => o.WithMessage("Enter path to eq log file")
                                                            .WithDefaultValue(manager.Config.eq_logpath));
            manager.Config.eq_logpath = eqlogfolder;
            

            var logs = new DirectoryInfo(manager.Config.eq_logpath)
                .GetFiles()
                .Where(f => f.Extension == ".txt" && !(f.Name == "dbg.txt" || f.Name == "MemoryStrategy.txt" || f.Name == "Sky.txt"))
                .OrderByDescending(f => f.LastWriteTime)
                .Take(10)
                .Select(f => f.FullName).ToList();

            var logFilePath = Prompt.Select<string>(o => {
                o.WithMessage("Select logfile")
                .WithItems(logs)
                .WithDefaultValue(logs.FirstOrDefault()); 
            });

            var mode = Prompt.Select<string>(o => { 
                o.WithMessage($"Full (parse all then quit){Environment.NewLine}Tail (continous monitoring)")
                .WithItems(new[] { "tail", "full" })
                .WithDefaultValue("tail"); });

            var selectedBatchsize = Prompt.Input<int>( o => { o.WithMessage("Batch size").WithDefaultValue(manager.Config.batch_size); });
            
            manager.Config.batch_size = selectedBatchsize;
            manager.SaveState();

            var logfileName = Path.GetFileName(logFilePath);

            string[] components = logfileName.Replace(".txt", "").Split("_");

            if (components.Length != 3)
            {
                throw new System.ArgumentException("Log file name must be standard pattern of eqlog_CharacterName_server.txt", logfileName);
            }

            string server = components[2];
            string playername = components[1];

            var roosterService = RoosterService.FromFile("Rampage World Tour_aradune-20230331-181949.txt");
            ILogSource source = mode == "tail" ? new EqLogStreamSource(eqlogfolder, logfileName) : new EqLogSource(logFilePath);
            var consumer = new SingleFilePerBatchConsumer(manager.Config.output_folder);
            Pipelines.PlayerActionPipeline.RunAsPlayerConsumer(playername, source, consumer, selectedBatchsize, roosterService);
        } 
    }
}



