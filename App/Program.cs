using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using CommandLine;
using Services;

namespace App
{
    public class BaseOptions
    {
        [Option('p', "player-name", Required = true, HelpText = "Name of player who was taking the log")]
        public string PlayerName { get; set; }

        [Option('s', "server-name", Required = true, HelpText = "Name of server where log was gathered from")]
        public string ServerName { get; set; }

        [Option('r', "root-directory", Required = true, HelpText = "The root directory of Everquest")]
        public string RootDirectory { get; set; }

        [Option('o', "output-directory", Required = true, HelpText = "The directory where parsed output will be written")]
        public string OutputDirectory { get; set; }

        [Option('t', "type", Required = true, HelpText = "Type of output, json or csv")]
        public string TypeOfOutput { get; set; }

        [Option('c', "combat-timeout-seconds", Required = true, HelpText = "Number of seconds before reappearing target should be considered new combat")]
        public int CombatTimeoutSeconds { get; set; }

        [Option('b', "batch-size", Required = false, Default = 20, HelpText = "Size of batch which will be read and processed as a batch, prefer smaller number for streaming consumers, larger number for batched consumers")]
        public int BatchSize { get; set; }

        public string LogFilePath
        {
            get
            {
                return Path.Combine(RootDirectory, "Logs", LogFileName);
            }
        }
        public string LogFileName
        {
            get
            {
                return
                    $"eqlog_{PlayerName}_{ServerName}.txt";
            }
        }
        public string FileExtension
        {
            get
            {
                return TypeOfOutput == "json" ? "json" : "csv";
            }
        }
        public string OutputFilePath
        {
            get
            {
                return Path.Combine(OutputDirectory, $"EqEvents-{DateTime.Now.ToFileTimeUtc()}.{FileExtension}");
            }
        }
    }

    [Verb("tail", HelpText = "Tail the file, only looking for new events")]
    public class TailOptions : BaseOptions { }

    [Verb("full", HelpText = "Fully parse the file, extracting all the events and then exit")]
    public class FullOptions : BaseOptions { }

    public class Program
    {
        static async Task<int> Main(string[] args)
        {


            return await CommandLine
                .Parser
                .Default
                .ParseArguments<TailOptions, FullOptions>(args)
                .MapResult<TailOptions, FullOptions, Task<int>>(async (
                    TailOptions opts
                ) =>
                {
                    //await TailRunner.RunWithTail(opts);
                    return 0;
                },
                async (FullOptions opts) =>
                {
                    //var source = new EqLogSource(opts.LogFilePath);
                    var source = new EqLogStreamSource(Path.Combine(opts.RootDirectory, "Logs"), opts.LogFileName);
                    //var consumer = new FileAppendConsumer(opts.OutputFilePath);
                    //var consumer = new BigQueryInsertConsumer();
                    //var consumer = new ObjectStorageConsumer();
                    var consumer = new ElasticsearchConsumer();
                    await new Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(opts.PlayerName, source, consumer, opts.BatchSize);
                    //var backupFileName = Path.Combine(@"C:\Games\eqlogs backups\", $"{opts.LogFileName}.{DateTime.Now.ToFileTimeUtc()}.bak");
                    //File.Move(opts.LogFilePath, backupFileName);

                    return 0;
                },
                async err => 1);
        }
    }
}
