using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography.X509Certificates;
using System.Threading;
using System.Threading.Tasks;
using System.Threading.Tasks.Dataflow;
using App.Pipelines.Consumers;
using App.Pipelines.MiddleLayer;
using App.Pipelines.Producers;
using App.Pipelines.Transformers;
using ParseService.Model;
using ParseService.Services.RaidServices;
using Services.Parsing;

namespace App.Pipelines
{
    public class PlayerActionPipeline
    {
        /// <summary>
        /// Event raised when a parse error occurs. Provides the error count.
        /// </summary>
        public static event Action<int, string>? OnParseError;

        public static void RunAsPlayerConsumer(string playerName, ILogSource source, IPlayerActionConsumer consumer, int batchSize, RoosterService roosterService, CancellationToken cancellationToken)
        {
            using var errorLogger = new ParseErrorLogger();
            
            var actorFixer = new FixActors(playerName);
            var afkmeasurer = new AFKMeasure();
            var markPlayerActions = new MarkPlayerActions(roosterService);

            var linkOptions = new DataflowLinkOptions { PropagateCompletion = true };
            var dataflowBlockOptions = new ExecutionDataflowBlockOptions { MaxDegreeOfParallelism = 16, BoundedCapacity = DataflowBlockOptions.Unbounded };

            var readLines = new TransformManyBlock<bool, string>(_ => source.Read(cancellationToken), dataflowBlockOptions);
            
            // Wrap the parser to catch exceptions and return failed parse instead of crashing
            var actionParserBlock = new TransformBlock<string, PlayerAction>(line =>
            {
                try
                {
                    return ActionParser.Parse(line);
                }
                catch (Exception ex)
                {
                    errorLogger.LogError(line, ex, "ActionParser.Parse");
                    OnParseError?.Invoke(errorLogger.ErrorCount, line);
                    return PlayerAction.FailedParse(line);
                }
            }, dataflowBlockOptions);
            
            // Wrap each transformation block to handle errors gracefully
            var fixActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(pa =>
            {
                try
                {
                    return actorFixer.FixActorAndTarget(pa);
                }
                catch (Exception ex)
                {
                    errorLogger.LogError(pa.ParsedLine ?? "(no line)", ex, "FixActors");
                    OnParseError?.Invoke(errorLogger.ErrorCount, pa.ParsedLine ?? "(no line)");
                    return PlayerAction.FailedParse(pa.ParsedLine ?? "");
                }
            }, dataflowBlockOptions);
            
            var markActorsBlock = new TransformBlock<PlayerAction, PlayerAction>(pa =>
            {
                try
                {
                    return markPlayerActions.MarkIsPlayer(pa);
                }
                catch (Exception ex)
                {
                    errorLogger.LogError(pa.ParsedLine ?? "(no line)", ex, "MarkIsPlayer");
                    OnParseError?.Invoke(errorLogger.ErrorCount, pa.ParsedLine ?? "(no line)");
                    return PlayerAction.FailedParse(pa.ParsedLine ?? "");
                }
            }, dataflowBlockOptions);
            
            var secondsSinceLastActionBlock = new TransformBlock<PlayerAction, PlayerAction>(pa =>
            {
                try
                {
                    return afkmeasurer.Update(pa);
                }
                catch (Exception ex)
                {
                    errorLogger.LogError(pa.ParsedLine ?? "(no line)", ex, "AFKMeasure");
                    OnParseError?.Invoke(errorLogger.ErrorCount, pa.ParsedLine ?? "(no line)");
                    return PlayerAction.FailedParse(pa.ParsedLine ?? "");
                }
            }, dataflowBlockOptions);
            
            var assignSequenceID = new TransformBlock<PlayerAction, PlayerAction>(pa =>
            {
                try
                {
                    return SequenceIdAssigner.Assign(pa);
                }
                catch (Exception ex)
                {
                    errorLogger.LogError(pa.ParsedLine ?? "(no line)", ex, "SequenceIdAssigner");
                    OnParseError?.Invoke(errorLogger.ErrorCount, pa.ParsedLine ?? "(no line)");
                    return PlayerAction.FailedParse(pa.ParsedLine ?? "");
                }
            }, dataflowBlockOptions);
            
            var assignCombatId = new TransformBlock<PlayerAction, PlayerAction>(pa =>
            {
                try
                {
                    return CompatParser.AssignCombatID(pa);
                }
                catch (Exception ex)
                {
                    errorLogger.LogError(pa.ParsedLine ?? "(no line)", ex, "AssignCombatID");
                    OnParseError?.Invoke(errorLogger.ErrorCount, pa.ParsedLine ?? "(no line)");
                    return PlayerAction.FailedParse(pa.ParsedLine ?? "");
                }
            }, dataflowBlockOptions);
            
            var batchActions = new BatchBlock<PlayerAction>(batchSize, new GroupingDataflowBlockOptions { BoundedCapacity = DataflowBlockOptions.Unbounded });
            var playerActionConsumer = new ActionBlock<PlayerAction[]>(consumer.ConsumeBatch, dataflowBlockOptions);

            // Timer to trigger batch flush periodically (every 5 seconds) so we don't wait for full batches
            using var batchFlushTimer = new Timer(_ => 
            {
                batchActions.TriggerBatch();
            }, null, TimeSpan.FromSeconds(5), TimeSpan.FromSeconds(5));

            readLines.LinkTo(actionParserBlock, linkOptions);
            
            // Filter to only include successful parses - failed parses are filtered out
            actionParserBlock.LinkTo(fixActorsBlock, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            actionParserBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            // Filter after each transformation to remove any that failed during processing
            fixActorsBlock.LinkTo(markActorsBlock, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            fixActorsBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            markActorsBlock.LinkTo(secondsSinceLastActionBlock, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            markActorsBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            secondsSinceLastActionBlock.LinkTo(assignCombatId, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            secondsSinceLastActionBlock.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            assignCombatId.LinkTo(assignSequenceID, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            assignCombatId.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            assignSequenceID.LinkTo(batchActions, linkOptions, p => p.ParseMatchType != ParseMatchTypes.ParseFailed);
            assignSequenceID.LinkTo(DataflowBlock.NullTarget<PlayerAction>(), linkOptions);
            
            batchActions.LinkTo(playerActionConsumer, linkOptions);

            // Post to start reading, then immediately complete the block
            // The TransformManyBlock will process the single posted item, enumerate all lines 
            // from the source, and then complete - propagating completion through the pipeline
            readLines.Post(true);
            readLines.Complete();

            // Create a task that completes when cancellation is requested
            var cancellationTask = Task.Delay(Timeout.Infinite, cancellationToken)
                .ContinueWith(_ => { }, TaskContinuationOptions.OnlyOnCanceled);

            // Wait for either: pipeline completion, pipeline fault, or cancellation
            try
            {
                // Wait for either the pipeline to complete normally, or cancellation
                var completedTask = Task.WhenAny(playerActionConsumer.Completion, cancellationTask).Result;

                // Check if the pipeline completed (successfully or with fault)
                if (playerActionConsumer.Completion.IsCompleted)
                {
                    // Trigger final batch flush
                    batchActions.TriggerBatch();
                    
                    // If it faulted, throw the exception
                    if (playerActionConsumer.Completion.IsFaulted)
                    {
                        throw playerActionConsumer.Completion.Exception!.InnerException 
                              ?? playerActionConsumer.Completion.Exception;
                    }
                    
                    // Pipeline completed successfully - just return
                    return;
                }

                // Check if any block in the pipeline faulted
                var allBlocks = new IDataflowBlock[] 
                { 
                    readLines, actionParserBlock, fixActorsBlock, markActorsBlock,
                    secondsSinceLastActionBlock, assignCombatId, assignSequenceID, 
                    batchActions, playerActionConsumer 
                };

                foreach (var block in allBlocks)
                {
                    if (block.Completion.IsFaulted)
                    {
                        batchActions.TriggerBatch();
                        
                        throw block.Completion.Exception!.InnerException 
                              ?? block.Completion.Exception;
                    }
                }

                // If cancelled, throw OperationCanceledException
                if (cancellationToken.IsCancellationRequested)
                {
                    batchActions.TriggerBatch();
                    
                    // Wait briefly for final batch to be processed
                    try
                    {
                        playerActionConsumer.Completion.Wait(TimeSpan.FromSeconds(2));
                    }
                    catch { /* Ignore timeout or errors during shutdown */ }
                    
                    throw new OperationCanceledException(cancellationToken);
                }
            }
            catch (OperationCanceledException)
            {
                batchActions.TriggerBatch();
                throw;
            }
            catch (AggregateException ae)
            {
                batchActions.TriggerBatch();
                
                var innerException = ae.Flatten().InnerExceptions.FirstOrDefault() ?? ae;
                throw new InvalidOperationException($"Pipeline error: {innerException.Message}", innerException);
            }
            finally
            {
                batchActions.TriggerBatch();
                
                // Log summary will be written by the Dispose method
                if (errorLogger.ErrorCount > 0)
                {
                    Console.WriteLine($"Parse errors logged to: {errorLogger.LogFilePath}");
                }
            }
        }
    }
}
