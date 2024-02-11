namespace LogParserService.Components.MiddleLayer
{
    internal interface IAFKConsumer
    {
        void Publish(string key, int value);
    }
}
