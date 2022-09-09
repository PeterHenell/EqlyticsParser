using Google.Api.Gax;
using Google.Apis.Auth.OAuth2;
using Google.Cloud.PubSub.V1;
using Grpc.Core;
using Services;
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;

public class PubSubConsumer : IActionConsumer
{
    private PublisherClient publisher;

    public PubSubConsumer(string projectId, string topicId)
    {
        TopicName topicName = TopicName.FromProjectTopic(projectId, topicId);

        var customSettings = new PublisherClient.Settings
        {
            BatchingSettings = new BatchingSettings(
                elementCountThreshold: 50,
                byteCountThreshold: 10240,
                delayThreshold: TimeSpan.FromMilliseconds(500))
        };

        publisher = new PublisherClientBuilder
        {
            TopicName = topicName,
            Settings = customSettings
        }.Build();

        //publisher = PublisherClient.Create(topicName);
        
    }

    public async Task Consume(IEnumerable<PlayerAction> actions)
    {
        foreach (var action in actions)
        {
            switch (action.ParseMatchType)
            {
                case ParseMatchTypes.Heal:
                case ParseMatchTypes.Hit:
                case ParseMatchTypes.Miss:
                case ParseMatchTypes.Skill:
                    {
                        await Publish(action);
                        break;
                    }
                case ParseMatchTypes.ParseFailed:
                    {
                        System.Console.WriteLine("Failed to parse" + PlayerActionFormatter.FormatCsv(action));
                        break;
                    }
            }
        }

    }

    private async Task Publish(PlayerAction action)
    {
        try
        {
            string message = await publisher.PublishAsync(PlayerActionFormatter.FormatJson(action));
        }
        catch (System.Exception ex)
        {
            System.Console.WriteLine(ex.ToString());
        }
    }

    // public async Task<int> PublishMessagesAsync(string projectId, string topicId, IEnumerable<string> messageTexts)
    // {
    //     TopicName topicName = TopicName.FromProjectTopic(projectId, topicId);
    //     PublisherClient publisher = await PublisherClient.CreateAsync(topicName);

    //     int publishedMessageCount = 0;
    //     var publishTasks = messageTexts.Select(async text =>
    //     {
    //         try
    //         {
    //             string message = await publisher.PublishAsync(text);
    //             Console.WriteLine($"Published message {message}");
    //             Interlocked.Increment(ref publishedMessageCount);
    //         }
    //         catch (Exception exception)
    //         {
    //             Console.WriteLine($"An error ocurred when publishing message {text}: {exception.Message}");
    //         }
    //     });
    //     await Task.WhenAll(publishTasks);
    //     return publishedMessageCount;
    // }
}