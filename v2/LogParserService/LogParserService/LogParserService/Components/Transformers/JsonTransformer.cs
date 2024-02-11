using System;
using Newtonsoft;
using Newtonsoft.Json;
using EqParseModels.Models;

namespace LogParserService.Components.Transformers
{
    internal class JsonTransformer
    {
        private static readonly JsonSerializerSettings settings;

        static JsonTransformer()
        {
            settings = new JsonSerializerSettings();
            settings.Converters.Add(new Newtonsoft.Json.Converters.StringEnumConverter());
            settings.NullValueHandling = NullValueHandling.Ignore;
        }

        public static Func<PlayerAction, string> Transform = (s) =>
        {
            return JsonConvert.SerializeObject(s, settings);
        };
    }
}