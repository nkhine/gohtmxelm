module Invaders exposing (main)

import BrokerPort exposing (Inbound(..), brokerIn, decode, ready, sendStateSet)
import Browser
import Html exposing (Html, button, div, h3, input, p, span, text)
import Html.Attributes exposing (class, maxlength, placeholder, value)
import Html.Events exposing (onClick, onInput)
import Json.Decode as Decode
import Json.Encode as Encode


type alias Invaders =
    { seq : Int
    , status : String
    , player : String
    , score : Int
    , lives : Int
    , wave : Int
    , lastAction : String
    , lastSource : String
    }


type alias Model =
    { ready : Bool
    , name : String
    , invaders : Maybe Invaders
    }


type Msg
    = BrokerIn Decode.Value
    | NameChanged String
    | Start
    | Toggle
    | Fire
    | Reset


main : Program Decode.Value Model Msg
main =
    Browser.element
        { init = \_ -> ( { ready = False, name = "", invaders = Nothing }, ready )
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

                Sse "invaders-state" data ->
                    let
                        decoded =
                            Decode.decodeValue invadersDecoder data |> Result.toMaybe

                        nextName =
                            case decoded of
                                Just game ->
                                    if model.name == "" then
                                        game.player

                                    else
                                        model.name

                                Nothing ->
                                    model.name
                    in
                    ( { model | invaders = decoded, name = nextName }, Cmd.none )

                _ ->
                    ( model, Cmd.none )

        NameChanged value ->
            ( { model | name = value }, Cmd.none )

        Start ->
            ( model, sendCommand [ ( "action", Encode.string "start" ), ( "name", Encode.string model.name ) ] )

        Toggle ->
            ( model, sendCommand [ ( "action", Encode.string "toggle" ) ] )

        Fire ->
            ( model, sendCommand [ ( "action", Encode.string "fire" ) ] )

        Reset ->
            ( model, sendCommand [ ( "action", Encode.string "reset" ) ] )


sendCommand : List ( String, Encode.Value ) -> Cmd Msg
sendCommand fields =
    sendStateSet "broker"
        "invadersCommand"
        (Encode.object (( "source", Encode.string "elm" ) :: fields))


invadersDecoder : Decode.Decoder Invaders
invadersDecoder =
    Decode.map8 Invaders
        (Decode.field "seq" Decode.int)
        (Decode.field "status" Decode.string)
        (Decode.field "player" Decode.string)
        (Decode.field "score" Decode.int)
        (Decode.field "lives" Decode.int)
        (Decode.field "wave" Decode.int)
        (Decode.field "lastAction" Decode.string)
        (Decode.field "lastSource" Decode.string)


view : Model -> Html Msg
view model =
    div []
        [ h3 [] [ text "Elm arcade panel" ]
        , p []
            [ span [ class (if model.ready then "badge-ready" else "badge-waiting") ]
                [ text (if model.ready then "broker ready" else "waiting") ]
            ]
        , input [ value model.name, placeholder "PLAYER NAME", maxlength 18, onInput NameChanged ] []
        , case model.invaders of
            Just game ->
                div []
                    [ p [] [ text ("score " ++ String.fromInt game.score ++ " / lives " ++ String.fromInt game.lives ++ " / wave " ++ String.fromInt game.wave) ]
                    , p [] [ text ("status " ++ String.toUpper game.status ++ " / seq " ++ String.fromInt game.seq) ]
                    , p [] [ text ("last " ++ game.lastAction ++ " via " ++ game.lastSource) ]
                    ]

            Nothing ->
                p [] [ text "waiting for invaders-state SSE" ]
        , div [ class "elm-actions" ]
            [ button [ onClick Start ] [ text "Elm start" ]
            , button [ onClick Toggle ] [ text "Elm pause/resume" ]
            , button [ onClick Fire ] [ text "Elm fire" ]
            , button [ onClick Reset ] [ text "Elm reset" ]
            ]
        ]
