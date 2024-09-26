using App.CommandLineModels;
using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using ParseService.Services.RaidServices;
using Sharprompt;
using System;
using System.IO;
using System.Threading.Tasks;


namespace App
{
    public class Program
    {
        static void Main(string[] args)
        {
            var result = Prompt.Bind<CommandLineModel>();
            var roosterService = RoosterService.FromFile("Rampage World Tour_aradune-20230331-181949.txt");
            var source = new EqLogStreamSource(result.EqRootDirectory, result.LogFileName);
            var consumer = new StdOutConsumer();
            Pipelines.PlayerActionPipeline.RunAsPlayerConsumer(result.PlayerName, source, consumer, result.BatchSize, roosterService);
        }
        // return await CommandLine
        //     .Parser
        //     .Default
        //     .ParseArguments<TailOptions, FullOptions, StdInOptions>(args)
        //     .MapResult<TailOptions, FullOptions, StdInOptions, Task<int>>(
        //     async (TailOptions opts) =>
        //     {
        //         var source = new EqLogStreamSource(opts.LogFileDirectory, opts.LogFileName);
        //         var consumer = GetConsumer(opts);
        //         await new Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(opts.PlayerName, source, consumer, opts.BatchSize, roosterService);
        //         return 0;
        //     },
        //     async (FullOptions opts) =>
        //     {
        //         var source = new EqLogSource(opts.LogFilePath);
        //         var consumer = GetConsumer(opts);
        //         await new Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(opts.PlayerName, source, consumer, opts.BatchSize, roosterService);

        //         return 0;
        //     },
        //     async (StdInOptions opts) =>
        //     {
        //         var source = new StdinProducer();
        //         var consumer = GetConsumer(opts);
        //         await new Pipelines.PlayerActionPipeline().RunAsPlayerConsumerAsync(opts.PlayerName, source, consumer, opts.BatchSize, roosterService);

        //         return 0;
        //     },
        //     async err => 1);
    }

    
}



