using System;
using Newtonsoft;
using Newtonsoft.Json;
using ParseService.Model;

namespace App.Pipelines.Transformers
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
            //if (s.ParseMatchType == ParseMatchTypes.ParseFailed)
            //{
            //    return null;
            //}
            return JsonConvert.SerializeObject(s, settings);
        };
    }
}