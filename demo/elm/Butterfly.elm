module Butterfly exposing (main)

import BrokerPort exposing (Inbound(..), brokerIn, decode, ready, sendStateSet)
import Browser
import Html exposing (Html, button, div, h3, p, span, text)
import Html.Attributes exposing (class)
import Html.Events exposing (onClick)
import Json.Decode as Decode
import Json.Encode as Encode


type alias Butterfly =
    { seq : Int
    , count : Int
    , palette : String
    , lastAction : String
    , lastSource : String
    , flying : Bool
    }


type alias Model =
    { ready : Bool
    , butterfly : Maybe Butterfly
    }


type Msg
    = BrokerIn Decode.Value
    | ToggleFlight
    | Reverse
    | Colours
    | Reset


main : Program Decode.Value Model Msg
main =
    Browser.element
        { init = \_ -> ( { ready = False, butterfly = Nothing }, ready )
        , update = update
        , view = view
        , subscriptions = \_ -> brokerIn BrokerIn
        }


update : Msg -> Model -> ( Model, Cmd Msg )
update msg model =
    case msg of
        BrokerIn value ->
            case decode value of
                BrokerReady ->
                    ( { model | ready = True }, Cmd.none )

                Sse "butterfly-state" data ->
                    ( { model | butterfly = Decode.decodeValue butterflyDecoder data |> Result.toMaybe }, Cmd.none )

                _ ->
                    ( model, Cmd.none )

        ToggleFlight ->
            ( model, sendCommand "toggle-flight" )

        Reverse ->
            ( model, sendCommand "reverse" )

        Colours ->
            ( model, sendCommand "cycle-palette" )

        Reset ->
            ( model, sendCommand "reset" )


sendCommand : String -> Cmd Msg
sendCommand action =
    sendStateSet "broker"
        "butterflyCommand"
        (Encode.object
            [ ( "action", Encode.string action )
            , ( "source", Encode.string "elm" )
            ]
        )


butterflyDecoder : Decode.Decoder Butterfly
butterflyDecoder =
    Decode.map6 Butterfly
        (Decode.field "seq" Decode.int)
        (Decode.field "count" Decode.int)
        (Decode.field "palette" (Decode.field "name" Decode.string))
        (Decode.field "lastAction" Decode.string)
        (Decode.field "lastSource" Decode.string)
        (Decode.field "flying" Decode.bool)


view : Model -> Html Msg
view model =
    div []
        [ h3 [] [ text "Elm butterfly panel" ]
        , p []
            [ span [ class (if model.ready then "badge-ready" else "badge-waiting") ]
                [ text (if model.ready then "broker ready" else "waiting") ]
            ]
        , case model.butterfly of
            Just b ->
                div []
                    [ p [] [ text ("seq " ++ String.fromInt b.seq ++ " / " ++ String.fromInt b.count ++ " butterflies / " ++ b.palette ++ " / " ++ flightLabel b.flying) ]
                    , p [] [ text ("last " ++ b.lastAction ++ " via " ++ b.lastSource) ]
                    ]

            Nothing ->
                p [] [ text "waiting for butterfly-state SSE" ]
        , div [ class "elm-actions" ]
            [ button [ onClick ToggleFlight ] [ text (toggleLabel model.butterfly) ]
            , button [ onClick Reverse ] [ text "Elm reverse" ]
            , button [ onClick Colours ] [ text "Elm colours" ]
            , button [ onClick Reset ] [ text "Elm reset" ]
            ]
        ]


flightLabel : Bool -> String
flightLabel flying =
    if flying then
        "flying"

    else
        "paused"


toggleLabel : Maybe Butterfly -> String
toggleLabel maybeButterfly =
    case maybeButterfly of
        Just b ->
            if b.flying then
                "Elm pause"

            else
                "Elm start"

        Nothing ->
            "Elm start"
