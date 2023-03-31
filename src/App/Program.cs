using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using CommandLine;
using ParseService.Services.RaidServices;
using System;
using System.IO;
using System.Threading.Tasks;

namespace App
{
    public class BaseOptions
    {
        [Option('p', "player-name", Required = true, HelpText = "Name of player who was taking the log")]
        public string PlayerName { get; set; }

        [Option('s', "server-name",Default = "Aradune", Required = true, HelpText = "Name of server where log was gathered from")]
        public string ServerName { get; set; }

        [Option('r', "root-directory", Default = ".", Required = false, HelpText = "The root directory of Everquest")]
        public string RootDirectory { get; set; }

        [Option('o', "output-directory", Default = ".", Required = false, HelpText = "The directory where parsed output will be written")]
        public string OutputDirectory { get; set; }

        [Option('t', "type", Default = "json", Required = true, HelpText = "Type of output, json or csv")]
        public string TypeOfOutput { get; set; }

        [Option('c', "combat-timeout-seconds", Required = true, Default = 10, HelpText = "Number of seconds before reappearing target should be considered new combat")]
        public int CombatTimeoutSeconds { get; set; }

        [Option('b', "batch-size", Required = false, Default = 20, HelpText = "Size of batch which will be read and processed as a batch, prefer smaller number for streaming consumers, larger number for batched consumers")]
        public int BatchSize { get; set; }

        [Option('m', "consumer", Required = false, Default = Consumers.ConsoleOutputConsumer, HelpText = "The Consumer which will be used to consumed parsed data. (ie the target)")]
        public Consumers Consumer { get; set; }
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
        public string OutputFileExtension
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
                return Path.Combine(OutputDirectory, $"EqEvents-{DateTime.Now.ToFileTimeUtc()}.{OutputFileExtension}");
            }
        }
        public string LogFileDirectory
        {
            get
            {
                return Path.Combine(RootDirectory, "Logs");
            }
        }

    }

    [Verb("tail", HelpText = "Tail the file, only looking for new events")]
    public class TailOptions : BaseOptions
    {

    }

    [Verb("full", HelpText = "Fully parse the file, extracting all the events and then exit")]
    public class FullOptions : BaseOptions { }

    [Verb("stdin", HelpText = "Parse reading stdin")]
    public class StdInOptions : BaseOptions { }


    public class Program
    {
        static async Task<int> Main(string[] args)
        {
            var roosterService = RoosterService.FromFile("Rampage World Tour_aradune-20230331-181949.txt");

            return await CommandLine
                .Parser
                .Default
                .ParseArguments<TailOptions, FullOptions, StdInOptions>(args)
                .MapResult<TailOptions, FullOptions, StdInOptions, Task<int>>(
                async (TailOptions opts) =>
                {
                    var source = new EqLogStreamSource(opts.LogFileDirectory, opts.LogFileName);
                    var consumer = GetConsumer(opts);
                    await new Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(opts.PlayerName, source, consumer, opts.BatchSize, roosterService);
                    return 0;
                },
                async (FullOptions opts) =>
                {
                    var source = new EqLogSource(opts.LogFilePath);
                    var consumer = GetConsumer(opts);
                    await new Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(opts.PlayerName, source, consumer, opts.BatchSize, roosterService);

                    return 0;
                },
                async (StdInOptions opts) =>
                {
                    var source = new StdinProducer();
                    var consumer = GetConsumer(opts);
                    await new Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(opts.PlayerName, source, consumer, opts.BatchSize, roosterService);

                    return 0;
                },
                async err => 1);
        }

        /// <summary>
        /// Factory for IPlayerActionConsumer
        /// </summary>
        /// <param name="opts"></param>
        /// <returns></returns>
        private static IPlayerActionConsumer GetConsumer(BaseOptions opts)
        {
            switch (opts.Consumer)
            {
                case Consumers.ElasticsearchConsumer:
                    return new ElasticsearchConsumer();

                case Consumers.FileAppendConsumer:
                    return new FileAppendConsumer(opts.OutputFilePath);

                case Consumers.BigQueryInsertConsumer:
                    return new BigQueryInsertConsumer();

                case Consumers.ObjectStorageConsumer:
                    return new ObjectStorageConsumer();
                case Consumers.ConsoleOutputConsumer:
                default:
                    return new StdOutConsumer();
            }
        }


    }
    public enum Consumers
    {
        ElasticsearchConsumer,
        FileAppendConsumer,
        BigQueryInsertConsumer,
        ObjectStorageConsumer,
        ConsoleOutputConsumer
    }
}
