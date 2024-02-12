using App.Pipelines.Producers;
using CommandLine;
using ElasticService;
using Google.Protobuf.WellKnownTypes;
using Grpc.Core;
using Grpc.Net.Client;
using LogParserService;
using System.Threading;


namespace App
{
    public class BaseOptions
    {
        [Option('p', "player-name", Required = true, HelpText = "Name of player who was taking the log")]
        public string PlayerName { get; set; }

        [Option('s', "server-name", Default = "Aradune", Required = true, HelpText = "Name of server where log was gathered from")]
        public string ServerName { get; set; }

        [Option('r', "root-directory", Default = ".", Required = true, HelpText = "The root directory of Everquest")]
        public string RootDirectory { get; set; }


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

    public class Program
    {
        static async Task<int> Main(string[] args)
        {


            return await CommandLine
                .Parser
                .Default
                .ParseArguments<TailOptions>(args)
                .MapResult(
                async (TailOptions opts) =>
                {
                    return await TailFIle(opts);
                },
                async err => 1);
        }

        private static async Task<int> TailFIle(TailOptions opts)
        {
            try
            {
                //var source = new EqLogStreamSource(opts.LogFileDirectory, opts.LogFileName);

                // The port number must match the port of the gRPC server.
                using var parseChannel = GrpcChannel.ForAddress("http://localhost:8181");
                using var consumerChannel = GrpcChannel.ForAddress("http://localhost:61587");

                var elasticClient = new ElasticService.ElasticService.ElasticServiceClient(consumerChannel);
                var parseClient = new LogParserService.EqLogParseService.EqLogParseServiceClient(parseChannel);

                var cancellationToken = new CancellationTokenSource();

                using var streamingCall = parseClient.ParseLine(null, cancellationToken: cancellationToken.Token);



                Task task = Task.WhenAll(new[]
                {

                    Task.Run(async () =>
                    {
                        //EqLogStreamSource reader = new EqLogStreamSource(opts.LogFileDirectory, opts.LogFileName);
                                
                        try
                        {
                            TextReaderSource reader = new TextReaderSource(File.OpenText(Path.Combine(opts.LogFileDirectory, opts.LogFileName)));
                            foreach (var line in reader.Read(false))
                            {
                                await streamingCall.RequestStream.WriteAsync(new ParseRequest { Logline = line });
                            }
                            await streamingCall.RequestStream.CompleteAsync();
                        }

                        catch (Exception e)
                        {
                            await Console.Out.WriteLineAsync(e.ToString());
                        }
                    }),

                    Task.Run(async () =>
                    {
                        try
                        {
                            var elasticCall = elasticClient.WriteLog(null, cancellationToken: cancellationToken.Token);

                            while (!cancellationToken.IsCancellationRequested && await streamingCall.ResponseStream.MoveNext())
                            {
                                var result = streamingCall.ResponseStream.Current;
                                var log = new LogLineRequest
                                {
                                    ActingActor = result.ActingActor,
                                    TargetActor = result.TargetActor,
                                    ActingActorIsPlayer = result.ActingActorIsPlayer,
                                    Action = result.Action,
                                    ActionId = result.ActionId,
                                    ActionSequence = result.ActionSequence,
                                    Amount = result.Amount,
                                    CombatId = result.CombatId,
                                    EventOccuredAt = result.EventOccuredAt,
                                    Extra = result.Extra,
                                    ParseMatchType = result.ParseMatchType,
                                    Skill = result.Skill,
                                    TargetActorIsPlayer = result.TargetActorIsPlayer,
                                    Type = result.Type,
                                    UnrealizedAmount = result.UnrealizedAmount,
                                    What = result.What
                                };
                                await elasticCall.RequestStream.WriteAsync(log);
                            }
                        }
                        catch (Exception e)
                        {
                            await Console.Out.WriteLineAsync(e.ToString());
                            throw;
                        }
                    })
                });

                try
                {
                    task.Wait(cancellationToken.Token);
                }
                catch (OperationCanceledException e)
                {
                    await streamingCall.RequestStream.CompleteAsync();
                }
            }
            catch (RpcException ex) when (ex.StatusCode == StatusCode.Cancelled)
            {
                Console.WriteLine("Stream cancelled.");
            }

            return 0;
        }
    }
}
