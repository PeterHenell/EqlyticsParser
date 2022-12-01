//using System;
//using System.Text;
//using Newtonsoft.Json;

//namespace Services
//{
//    public class PlayerActionFormatter
//    {
//        private Func<PlayerAction, string> formatter;

//        private PlayerActionFormatter(Func<PlayerAction, string> formatter)
//        {
//            this.formatter = formatter;
//        }

//        public static PlayerActionFormatter GetCsvFormatter()
//        {
//            return new PlayerActionFormatter(FormatCsv);
//        }
//        public static PlayerActionFormatter GetJsonFormatter()
//        {
//            return new PlayerActionFormatter(FormatJson);
//        }

//        public string Format(PlayerAction pa)
//        {
//            return formatter(pa);
//        }

//        public static string FormatCsv(PlayerAction action)
//        {
//            return $"{action.ActionSequence}|{action.EventOccuredAt}|{action.ActingActor}|{action.Action}|{action.Amount}|{action.TargetActor}|{action.Type}|{action.Extra}|{action.UnrealizedAmount}|{action.Skill}|{action.What}|{action.ParseMatchType.ToString()}".Replace(',', ' ').Replace('|', ',');
//        }

//        public static string FormatJson(PlayerAction action)
//        {
//            var settings = new JsonSerializerSettings();
//            settings.Converters.Add(new Newtonsoft.Json.Converters.StringEnumConverter());
//            settings.NullValueHandling = NullValueHandling.Ignore;

//            return JsonConvert.SerializeObject(action, settings);
//        }
//    }
//}